package plan

import (
	"fmt"
	"io/fs"
	"path"

	"github.com/jightning/establish-ai/internal/module"
	"github.com/jightning/establish-ai/internal/skills"
)

// SkillsTarget is where vendored skill trees are copied inside a project.
const SkillsTarget = ".claude/skills"

// Plugins is everything Build needs to turn a module's `enables` list into
// concrete actions.
//
// The decision is not the module's to make: a plugin that ships skill files can
// be vendored, and one that is an MCP server, agent, or hook can only be
// declared. Which is which comes from the generated manifest.
type Plugins struct {
	Manifest skills.Manifest
	// Root is the templates filesystem holding vendored skill trees.
	Root fs.FS
}

// expandPlugins turns one module's enabled plugins into copy actions for
// vendored skills and a settings contribution for everything else.
func expandPlugins(m module.Module, p Plugins, counted map[string]bool) ([]Action, map[string]any, int, error) {
	var actions []Action
	declared := map[string]any{}
	tokens := 0

	markets := map[string]any{}

	for _, name := range m.Enables {
		info, known := p.Manifest.Plugin(name)
		if !known {
			return nil, nil, 0, fmt.Errorf("module %s enables unknown plugin %q; run `make vendor-skills` to record it", m.ID, name)
		}
		if !counted[name] {
			tokens += info.ContextTokens
			counted[name] = true
		}

		if info.Vendorable() {
			target := m.SkillsTarget
			if target == "" {
				target = SkillsTarget
			}
			copied, err := vendoredActions(m.ID, name, target, info, p.Root)
			if err != nil {
				return nil, nil, 0, err
			}
			actions = append(actions, copied...)
			continue
		}
		if m.SkillsTarget != "" {
			return nil, nil, 0, fmt.Errorf("module %s: plugin %q needs vendored skills to use skills_target", m.ID, name)
		}

		declared[pluginKey(name, info.Marketplace)] = true

		// A declared plugin is useless without the entry telling Claude Code
		// where its marketplace is, and only marketplaces actually used are
		// written, so a project never carries a source it does not draw from.
		if mk, ok := p.Manifest.Marketplaces[info.Marketplace]; ok {
			markets[info.Marketplace] = map[string]any{
				"source": map[string]any{"source": mk.Source, "repo": mk.Repo},
			}
		}
	}

	if len(declared) == 0 {
		return actions, nil, tokens, nil
	}
	settings := map[string]any{"enabledPlugins": declared}
	if len(markets) > 0 {
		settings["extraKnownMarketplaces"] = markets
	}
	return actions, settings, tokens, nil
}

// vendoredActions copies one plugin's skill tree into the project.
func vendoredActions(moduleID, name, target string, info skills.Plugin, root fs.FS) ([]Action, error) {
	if root == nil {
		return nil, fmt.Errorf("module %s enables %q as a vendored skill, but no skills tree is available", moduleID, name)
	}

	var actions []Action
	err := fs.WalkDir(root, info.Path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("vendored skill %q contains a non-regular file %q", name, p)
		}

		rel, err := relativeTo(info.Path, p)
		if err != nil {
			return err
		}
		actions = append(actions, Action{
			Path:         path.Join(target, rel),
			Kind:         KindCopy,
			Source:       LiteralSource{FS: root, Path: p, Origin: moduleID},
			SkillPayload: true,
			Owners:       []string{moduleID},
		})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("module %s: vendored skill %q: %w", moduleID, name, err)
	}
	return actions, nil
}

// pluginKey is the settings key that enables a plugin, "name@marketplace".
func pluginKey(name, marketplace string) string {
	if marketplace == "" {
		return name
	}
	return name + "@" + marketplace
}
