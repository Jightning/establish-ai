// Package selection decides which modules apply to a set of ratings.
package selection

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jightning/establish-ai/internal/expr"
	"github.com/jightning/establish-ai/internal/module"
)

// Resolve returns the modules that apply, in application order.
//
// Order is (priority, id) and is fully determined by the inputs, which is what
// makes fragment assembly and the preview stable between runs.
func Resolve(mods []module.Module, env expr.Env) ([]module.Module, error) {
	byID := make(map[string]module.Module, len(mods))
	for _, m := range mods {
		byID[m.ID] = m
	}

	selected := make(map[string]bool, len(mods))
	for _, m := range mods {
		if m.Matches(env) {
			selected[m.ID] = true
		}
	}

	if err := pullRequirements(byID, selected); err != nil {
		return nil, err
	}
	if err := checkConflicts(byID, selected); err != nil {
		return nil, err
	}

	out := make([]module.Module, 0, len(selected))
	for id := range selected {
		out = append(out, byID[id])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// pullRequirements adds transitively required modules to the selection.
//
// The loop is bounded by the module count, so a requires-cycle terminates
// rather than hanging: a cycle simply selects every module in it.
func pullRequirements(byID map[string]module.Module, selected map[string]bool) error {
	for changed := true; changed; {
		changed = false
		for id := range selected {
			for _, req := range byID[id].Requires {
				if _, ok := byID[req]; !ok {
					return fmt.Errorf("module %q requires unknown module %q", id, req)
				}
				if !selected[req] {
					selected[req] = true
					changed = true
				}
			}
		}
	}
	return nil
}

// checkConflicts rejects a selection containing a declared incompatibility.
func checkConflicts(byID map[string]module.Module, selected map[string]bool) error {
	var found []string
	for id := range selected {
		for _, other := range byID[id].Conflicts {
			if selected[other] && id < other {
				found = append(found, fmt.Sprintf("%s conflicts with %s", id, other))
			}
		}
	}
	if len(found) > 0 {
		sort.Strings(found)
		return fmt.Errorf("incompatible modules selected: %s", strings.Join(found, "; "))
	}
	return nil
}
