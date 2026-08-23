package plan

import (
	"fmt"

	"github.com/jightning/establish-ai/internal/module"
)

// applyMirrors copies planned files to the extra paths modules ask for.
//
// The mirror shares the original's Source rather than re-reading anything, so
// the two files are the same bytes by construction. This runs after everything
// else because a mirror can only point at a file the plan already produces,
// including an assembled one.
func applyMirrors(p *Plan, mods []module.Module, indexByPath map[string]int) error {
	var added []Action

	for _, m := range mods {
		for _, rule := range m.Mirror {
			i, ok := indexByPath[rule.Source]
			if !ok {
				return fmt.Errorf("module %s mirrors %q, which nothing in this plan produces", m.ID, rule.Source)
			}
			if _, taken := indexByPath[rule.Target]; taken {
				return fmt.Errorf("module %s mirrors to %q, which another module already claims", m.ID, rule.Target)
			}

			source := p.Actions[i]
			indexByPath[rule.Target] = len(p.Actions) + len(added)
			added = append(added, Action{
				Path:   rule.Target,
				Kind:   KindMirror,
				Source: source.Source,
				Owners: []string{m.ID},
				Detail: "mirrors " + rule.Source,
			})
		}
	}

	p.Actions = append(p.Actions, added...)
	return nil
}

// dropMirroredOriginal removes the assembled instruction document when every
// selected assistant already has its own copy.
//
// Writing both AGENTS.md and .claude/CLAUDE.md leaves two files saying the same
// thing. The original is kept when a module asks for it, or when nothing
// mirrored it at all, which is what makes AGENTS.md the sensible default for a
// project that names no assistant.
func dropMirroredOriginal(p *Plan, mods []module.Module, path string) {
	mirrored := false
	for _, a := range p.Actions {
		if a.Kind == KindMirror && a.Detail == "mirrors "+path {
			mirrored = true
			break
		}
	}
	if !mirrored {
		return
	}

	for _, m := range mods {
		for _, keep := range m.Keep {
			if keep == path {
				return
			}
		}
	}

	kept := p.Actions[:0]
	for _, a := range p.Actions {
		if a.Path == path && a.Kind != KindMirror {
			continue
		}
		kept = append(kept, a)
	}
	p.Actions = kept
}
