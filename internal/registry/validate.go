package registry

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/jightning/establish-ai/internal/choice"
	"github.com/jightning/establish-ai/internal/expr"
	"github.com/jightning/establish-ai/internal/module"
	"github.com/jightning/establish-ai/internal/render"
)

// Validate checks the whole registry for problems that would otherwise surface
// as a confusing failure much later.
//
// Everything checkable at load time is checked here, so `--validate` is a
// complete answer to "are my templates correct?" and a typo can never produce a
// module that silently never matches.
func Validate(reg *Registry) error {
	var problems []string

	if len(reg.Axes) == 0 {
		problems = append(problems, "registry declares no axes")
	}
	knownAxes := make(map[string]bool, len(reg.Axes))
	for _, a := range reg.Axes {
		knownAxes[a.ID] = true
	}
	knownChoices := make(map[string]choice.Choice, len(reg.Choices))
	for _, c := range reg.Choices {
		knownChoices[c.ID] = c
	}

	knownModules := make(map[string]bool, len(reg.Modules))
	for _, m := range reg.Modules {
		if knownModules[m.ID] {
			problems = append(problems, fmt.Sprintf("duplicate module id %q", m.ID))
		}
		knownModules[m.ID] = true
	}

	for _, m := range reg.Modules {
		problems = append(problems, validateModule(m, knownAxes, knownChoices, knownModules)...)
	}
	problems = append(problems, checkInert(reg)...)

	if len(problems) > 0 {
		return fmt.Errorf("invalid template registry:\n  - %s", strings.Join(problems, "\n  - "))
	}
	return nil
}

func validateModule(m module.Module, knownAxes map[string]bool, knownChoices map[string]choice.Choice, knownModules map[string]bool) []string {
	var problems []string
	label := func(format string, args ...any) {
		problems = append(problems, m.Origin+": "+fmt.Sprintf(format, args...))
	}

	for _, u := range expr.Uses(m.When) {
		if problem := checkUse(u, knownAxes, knownChoices); problem != "" {
			label("%s", problem)
		}
	}
	for _, id := range m.Requires {
		if !knownModules[id] {
			label("requires unknown module %q", id)
		}
		if id == m.ID {
			label("requires itself")
		}
	}
	for _, id := range m.Conflicts {
		if !knownModules[id] {
			label("conflicts with unknown module %q", id)
		}
		if id == m.ID {
			label("conflicts with itself")
		}
	}

	problems = append(problems, checkContextBudget(m)...)

	for _, p := range m.SourcePaths() {
		if _, err := fs.Stat(m.Root, p); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				label("references missing file %q", p)
			} else {
				label("cannot read %q: %v", p, err)
			}
		}
	}

	// Templates are parsed now rather than at write time, so a broken one is
	// reported before any project has been touched.
	for _, r := range m.Render {
		data, err := fs.ReadFile(m.Root, r.Source)
		if err != nil {
			continue // already reported as a missing file above
		}
		if err := render.Check(m.ID+"/"+r.Source, data); err != nil {
			label("%v", err)
		}
	}

	return problems
}

// checkUse reports whether one identifier reference is valid: that the
// identifier is declared, and that the condition uses it the way its
// declaration allows.
//
// Type errors are caught here rather than at evaluation, where a mismatch would
// silently read as false and the module would never match.
func checkUse(u expr.Use, knownAxes map[string]bool, knownChoices map[string]choice.Choice) string {
	c, isChoice := knownChoices[u.Ident]

	if u.Kind == expr.UseNumber {
		if isChoice {
			return fmt.Sprintf("condition compares choice %q against a number", u.Ident)
		}
		if !knownAxes[u.Ident] {
			return fmt.Sprintf("condition references unknown axis %q", u.Ident)
		}
		return ""
	}

	if !isChoice {
		if knownAxes[u.Ident] {
			return fmt.Sprintf("condition uses axis %q as a choice; an axis is compared against a number", u.Ident)
		}
		return fmt.Sprintf("condition references unknown choice %q", u.Ident)
	}

	switch u.Kind {
	case expr.UseBool:
		if c.Kind != choice.KindBool {
			return fmt.Sprintf("choice %q is a %s and cannot be used bare; compare it explicitly", u.Ident, c.Kind)
		}
	case expr.UseString:
		if c.Kind != choice.KindEnum {
			return fmt.Sprintf("choice %q is a %s and cannot be compared against a string", u.Ident, c.Kind)
		}
		if !declares(c, u.Value) {
			return fmt.Sprintf("choice %q has no value %q", u.Ident, u.Value)
		}
	case expr.UseSet:
		if c.Kind != choice.KindMulti {
			return fmt.Sprintf("choice %q is a %s, so \"in\" does not apply to it", u.Ident, c.Kind)
		}
		if !declares(c, u.Value) {
			return fmt.Sprintf("choice %q has no value %q", u.Ident, u.Value)
		}
	}
	return ""
}

func declares(c choice.Choice, value string) bool {
	for _, v := range c.ValueIDs() {
		if v == value {
			return true
		}
	}
	return false
}
