package registry

import (
	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/choice"
	"github.com/jightning/establish-ai/internal/expr"
)

// OptionsForAssistants derives the wizard's controls from the same conditions
// that select templates. It leaves the saved settings and registry intact.
func (r *Registry) OptionsForAssistants(has func(string) bool) ([]axis.Axis, []choice.Choice) {
	const assistants = "assistants"
	uses := make(map[string][]expr.Use)
	for _, m := range r.Modules {
		for _, use := range expr.UsesForSet(m.When, assistants, has) {
			uses[use.Ident] = append(uses[use.Ident], use)
		}
	}

	var axes []axis.Axis
	for _, a := range r.Axes {
		levels := levelsForUses(uses[a.ID])
		if len(levels) < 2 {
			continue
		}
		available := make([]axis.Level, 0, len(levels))
		for _, value := range levels {
			if level, ok := a.Level(value); ok {
				available = append(available, level)
			}
		}
		a.Levels = available
		axes = append(axes, a)
	}

	var choices []choice.Choice
	for _, c := range r.Choices {
		if c.ID == assistants {
			choices = append(choices, c)
			continue
		}
		if len(uses[c.ID]) == 0 {
			continue
		}
		if c.Kind == choice.KindMulti {
			visible := make(map[string]bool)
			for _, use := range uses[c.ID] {
				visible[use.Value] = true
			}
			var values []choice.Value
			for _, value := range c.Values {
				if visible[value.ID] {
					values = append(values, value)
				}
			}
			c.Values = values
		}
		choices = append(choices, c)
	}
	return axes, choices
}
