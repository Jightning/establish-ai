package registry

import (
	"fmt"

	"github.com/jightning/establish-ai/internal/choice"
	"github.com/jightning/establish-ai/internal/expr"
)

// checkInert reports every selectable value that no condition can distinguish.
//
// An option that changes nothing is a defect: it asks the user a question whose
// answer is ignored. Declaring one is almost always a template that was renamed
// or never written, so this is an error rather than a warning. The practical
// effect is that a new choice value and the module consuming it must land in
// the same change.
func checkInert(reg *Registry) []string {
	var problems []string

	for _, a := range reg.Axes {
		levels := Levels(reg, a.ID)
		if len(levels) < 2 {
			problems = append(problems, fmt.Sprintf(
				"axis %q is inert: no module condition references it, so every rating behaves identically", a.ID))
			continue
		}
		for _, l := range a.Levels {
			if !containsInt(levels, l.At) {
				problems = append(problems, fmt.Sprintf(
					"axis %q labels level %d, but templates only distinguish %v", a.ID, l.At, levels))
			}
		}
		// A reachable level with no label renders as a bare number, which asks
		// the user to understand a threshold they cannot see.
		for _, value := range levels {
			if _, ok := a.Level(value); !ok {
				problems = append(problems, fmt.Sprintf(
					"axis %q reaches level %d but does not name it; add it to levels in axes.yaml", a.ID, value))
			}
		}
	}

	seenValue, seenIdent := referenced(reg)

	for _, c := range reg.Choices {
		if !seenIdent[c.ID] {
			problems = append(problems, fmt.Sprintf(
				"choice %q is inert: no module condition references it", c.ID))
			continue
		}
		if c.Kind == choice.KindBool {
			continue
		}
		for _, v := range c.ValueIDs() {
			if !seenValue[c.ID+"="+v] {
				problems = append(problems, fmt.Sprintf(
					"choice %q offers value %q, which no module condition tests", c.ID, v))
			}
		}
	}

	return problems
}

// referenced indexes what module conditions actually look at: which
// identifiers, and which of their values.
func referenced(reg *Registry) (values, idents map[string]bool) {
	values = map[string]bool{}
	idents = map[string]bool{}
	for _, m := range reg.Modules {
		for _, u := range expr.Uses(m.When) {
			idents[u.Ident] = true
			if u.Kind == expr.UseString || u.Kind == expr.UseSet {
				values[u.Ident+"="+u.Value] = true
			}
		}
	}
	return values, idents
}

func containsInt(list []int, want int) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
