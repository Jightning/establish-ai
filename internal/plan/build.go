package plan

import (
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/jightning/establish-ai/internal/module"
	"github.com/jightning/establish-ai/internal/render"
	"github.com/jightning/establish-ai/internal/safepath"
)

// Build expands selected modules into a Plan.
//
// It reads the template filesystems — a directory copy cannot be expanded
// without listing it — but never reads or writes the target directory. Given
// the same modules and context it produces a byte-identical plan.
func Build(target string, mods []module.Module, ctx render.Context, plugins Plugins) (Plan, error) {
	p := Plan{Target: target, Context: ctx, Modules: make([]string, 0, len(mods))}

	// indexByPath locates the action already claiming a path, so a second claim
	// marks that one action as conflicted instead of adding a duplicate entry.
	indexByPath := make(map[string]int)
	fragmentsByTarget := make(map[string][]FragmentPart)
	countedPlugins := make(map[string]bool)
	var settingsParts []JSONPart

	for _, m := range mods {
		p.Modules = append(p.Modules, m.ID)
		p.Effort += m.Effort

		copyActions, err := expandCopies(m)
		if err != nil {
			return Plan{}, err
		}
		p.ContextTokens += copiedSkillTokens(copyActions)
		renderActions, err := expandRenders(m)
		if err != nil {
			return Plan{}, err
		}
		pluginActions, declared, tokens, err := expandPlugins(m, plugins, countedPlugins)
		if err != nil {
			return Plan{}, err
		}
		p.ContextTokens += tokens
		for _, rule := range m.Settings {
			settingsParts = append(settingsParts, JSONPart{Module: m.ID, Value: rule.Value})
		}
		if declared != nil {
			settingsParts = append(settingsParts, JSONPart{Module: m.ID, Value: declared})
		}

		merged := append(copyActions, renderActions...)
		merged = append(merged, pluginActions...)
		for _, a := range merged {
			if i, taken := indexByPath[a.Path]; taken {
				markConflict(&p.Actions[i], m.ID)
				continue
			}
			indexByPath[a.Path] = len(p.Actions)
			p.Actions = append(p.Actions, a)
		}

		for _, f := range m.Fragments {
			fragmentsByTarget[f.Target] = append(fragmentsByTarget[f.Target], FragmentPart{
				FS:      m.Root,
				Path:    f.Source,
				Origin:  m.ID,
				Order:   f.Order,
				Section: f.Section,
				Replace: f.Replace,
			})
		}
	}

	// buildFragmentActions may mark existing actions as conflicted, so it must
	// run to completion before the slice is appended to.
	fragmentActions := buildFragmentActions(fragmentsByTarget, indexByPath, p.Actions, mods)
	p.Actions = append(p.Actions, fragmentActions...)

	if a, ok := buildSettingsAction(settingsParts, indexByPath, p.Actions); ok {
		p.Actions = append(p.Actions, a)
	}

	// Index the assembled and settings actions so mirrors can find them.
	for i, a := range p.Actions {
		indexByPath[a.Path] = i
	}
	if err := applyMirrors(&p, mods, indexByPath); err != nil {
		return Plan{}, err
	}
	if i, ok := indexByPath[module.ContextFileTarget]; ok {
		a := p.Actions[i]
		if err := checkContextBudget(a); err != nil {
			return Plan{}, err
		}
		tokens, err := contextFileTokens(a, ctx)
		if err != nil {
			return Plan{}, err
		}
		p.ContextTokens += tokens
	}
	dropMirroredOriginal(&p, mods, module.ContextFileTarget)

	sortActions(p.Actions)
	return p, nil
}

// markConflict turns an existing action into a conflict, recording the module
// that collided with it.
func markConflict(a *Action, claimant string) {
	a.Status = StatusConflict
	a.Source = nil
	if !contains(a.Owners, claimant) {
		a.Owners = append(a.Owners, claimant)
	}
	a.Detail = "claimed by " + strings.Join(a.Owners, " and ")
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// expandCopies turns one module's copy rules into actions, walking directories.
func expandCopies(m module.Module) ([]Action, error) {
	var actions []Action
	for _, rule := range m.Copy {
		info, err := fs.Stat(m.Root, rule.Source)
		if err != nil {
			return nil, fmt.Errorf("module %s: copy source %q: %w", m.ID, rule.Source, err)
		}
		if !info.IsDir() {
			actions = append(actions, Action{
				Path:   rule.Target,
				Kind:   KindCopy,
				Source: LiteralSource{FS: m.Root, Path: rule.Source, Origin: m.ID},
				Owners: []string{m.ID},
			})
			continue
		}

		walked, err := walkCopyDir(m, rule)
		if err != nil {
			return nil, err
		}
		actions = append(actions, walked...)
	}
	return actions, nil
}

// walkCopyDir expands a directory copy rule into one action per contained file.
func walkCopyDir(m module.Module, rule module.CopyRule) ([]Action, error) {
	var actions []Action
	err := fs.WalkDir(m.Root, rule.Source, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// A symlink inside a template could point anywhere on the host. Refuse
		// rather than resolving it: template payloads are plain files.
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("module %s: %q is a symlink; template payloads must be regular files", m.ID, p)
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("module %s: %q is not a regular file", m.ID, p)
		}

		rel, err := relativeTo(rule.Source, p)
		if err != nil {
			return fmt.Errorf("module %s: %w", m.ID, err)
		}
		target, err := safepath.Rel(path.Join(rule.Target, rel))
		if err != nil {
			return fmt.Errorf("module %s: copy target for %q: %w", m.ID, p, err)
		}

		actions = append(actions, Action{
			Path:   target,
			Kind:   KindCopy,
			Source: LiteralSource{FS: m.Root, Path: p, Origin: m.ID},
			Owners: []string{m.ID},
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return actions, nil
}

// expandRenders turns one module's render rules into actions.
func expandRenders(m module.Module) ([]Action, error) {
	var actions []Action
	for _, rule := range m.Render {
		info, err := fs.Stat(m.Root, rule.Source)
		if err != nil {
			return nil, fmt.Errorf("module %s: render source %q: %w", m.ID, rule.Source, err)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("module %s: render source %q is a directory; render takes single files", m.ID, rule.Source)
		}
		actions = append(actions, Action{
			Path:   rule.Target,
			Kind:   KindRender,
			Source: TemplateSource{FS: m.Root, Path: rule.Source, Origin: m.ID},
			Owners: []string{m.ID},
		})
	}
	return actions, nil
}

// buildFragmentActions collapses each fragment target into a single assembled
// action, ordered by (order, module priority, module ID).
//
// A fragment target that a copy or render rule already claims is a conflict:
// the existing action is marked rather than a competing one added.
func buildFragmentActions(byTarget map[string][]FragmentPart, indexByPath map[string]int, existing []Action, mods []module.Module) []Action {
	priority := make(map[string]int, len(mods))
	for _, m := range mods {
		priority[m.ID] = m.Priority
	}

	targets := make([]string, 0, len(byTarget))
	for t := range byTarget {
		targets = append(targets, t)
	}
	sort.Strings(targets)

	actions := make([]Action, 0, len(targets))
	for _, target := range targets {
		parts := byTarget[target]
		sort.SliceStable(parts, func(i, j int) bool {
			a, b := parts[i], parts[j]
			if a.Order != b.Order {
				return a.Order < b.Order
			}
			if priority[a.Origin] != priority[b.Origin] {
				return priority[a.Origin] < priority[b.Origin]
			}
			return a.Origin < b.Origin
		})

		owners := make([]string, 0, len(parts))
		for _, p := range parts {
			owners = append(owners, p.Origin)
		}

		// A rendered file is a base that fragments extend, which is how
		// CLAUDE.md gets a templated skeleton with per-project sections filled
		// in. Any other existing claim is still a genuine conflict: two modules
		// copying different bytes to one path cannot be reconciled.
		if i, taken := indexByPath[target]; taken {
			if existing[i].Kind != KindRender {
				markConflict(&existing[i], parts[0].Origin)
				continue
			}
			existing[i].Kind = KindAssemble
			existing[i].Source = AssembledSource{Base: existing[i].Source, Parts: parts}
			existing[i].Owners = append(existing[i].Owners, owners...)
			continue
		}

		actions = append(actions, Action{
			Path:   target,
			Kind:   KindAssemble,
			Source: AssembledSource{Parts: parts},
			Owners: owners,
		})
	}
	return actions
}

// relativeTo returns child's path relative to base, for slash-separated fs
// paths. fs paths are always slash-separated, so filepath.Rel is not used.
func relativeTo(base, child string) (string, error) {
	if base == child {
		return path.Base(child), nil
	}
	prefix := base + "/"
	if len(child) <= len(prefix) || child[:len(prefix)] != prefix {
		return "", fmt.Errorf("%q is not inside %q", child, base)
	}
	return child[len(prefix):], nil
}

// buildSettingsAction collapses every module's settings contribution into the
// single merged JSON document, reporting whether there was anything to write.
//
// A collision between two modules is surfaced on the action rather than
// resolved, so the preview shows it and apply refuses.
func buildSettingsAction(parts []JSONPart, indexByPath map[string]int, existing []Action) (Action, bool) {
	if len(parts) == 0 {
		return Action{}, false
	}

	owners := make([]string, 0, len(parts))
	for _, part := range parts {
		if !contains(owners, part.Module) {
			owners = append(owners, part.Module)
		}
	}

	if i, taken := indexByPath[module.SettingsTarget]; taken {
		markConflict(&existing[i], owners[0])
		return Action{}, false
	}

	a := Action{
		Path:   module.SettingsTarget,
		Kind:   KindSettings,
		Source: MergedJSONSource{Parts: parts},
		Owners: owners,
	}
	if _, conflicts := MergeJSON(parts); len(conflicts) > 0 {
		a.Status = StatusConflict
		a.Source = nil
		a.Detail = conflicts[0]
	}
	return a, true
}
