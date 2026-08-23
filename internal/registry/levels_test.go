package registry

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/choice"
	"github.com/jightning/establish-ai/internal/module"
)

// build makes a registry from conditions alone. Each module gets a trivial
// fragment so it contributes something.
func build(t *testing.T, axes []axis.Axis, choices []choice.Choice, conditions map[string]string) *Registry {
	t.Helper()

	reg := &Registry{Axes: axes, Choices: choices}
	for id, cond := range conditions {
		src := "id: " + id + "\nname: " + id + "\n"
		if cond != "" {
			src += "when: '" + cond + "'\n"
		}
		src += "fragments:\n  - target: NOTES.md\n    source: f.md\n"

		root := fstest.MapFS{"f.md": &fstest.MapFile{Data: []byte("- note\n")}}
		m, err := module.Parse([]byte(src), root, "test/"+id)
		if err != nil {
			t.Fatalf("parsing %s: %v", id, err)
		}
		reg.Modules = append(reg.Modules, m)
	}
	return reg
}

func TestLevelsCollapseIndistinguishableValues(t *testing.T) {
	axes := []axis.Axis{{ID: "frontend", Label: "Frontend"}}

	one := build(t, axes, nil, map[string]string{"a": "frontend >= 6"})
	if got := Levels(one, "frontend"); len(got) != 2 || got[0] != 0 || got[1] != 6 {
		t.Errorf("single threshold gave levels %v, want [0 6]", got)
	}

	two := build(t, axes, nil, map[string]string{"a": "frontend >= 6", "b": "frontend >= 9"})
	if got := Levels(two, "frontend"); len(got) != 3 || got[2] != 9 {
		t.Errorf("two thresholds gave levels %v, want 3 levels ending at 9", got)
	}
}

func TestAxisWithNoConditionIsInert(t *testing.T) {
	reg := build(t,
		[]axis.Axis{{ID: "frontend", Label: "Frontend"}, {ID: "unused", Label: "Unused"}},
		nil,
		map[string]string{"a": "frontend >= 6"})

	err := Validate(reg)
	if err == nil {
		t.Fatal("an axis no condition references should be rejected")
	}
	if !strings.Contains(err.Error(), "unused") || !strings.Contains(err.Error(), "inert") {
		t.Errorf("error should name the inert axis, got %q", err)
	}
}

func TestUntestedChoiceValueIsInert(t *testing.T) {
	reg := build(t,
		[]axis.Axis{{ID: "frontend", Label: "Frontend"}},
		[]choice.Choice{{
			ID: "languages", Label: "Languages", Kind: choice.KindMulti,
			Values: []choice.Value{{ID: "go"}, {ID: "rust"}},
		}},
		map[string]string{"a": "frontend >= 6", "b": `"go" in languages`})

	err := Validate(reg)
	if err == nil {
		t.Fatal("a choice value no condition tests should be rejected")
	}
	if !strings.Contains(err.Error(), "rust") {
		t.Errorf("error should name the untested value, got %q", err)
	}
}

func TestConditionUsingAChoiceAsAnAxisIsRejected(t *testing.T) {
	reg := build(t,
		[]axis.Axis{{ID: "frontend", Label: "Frontend"}},
		[]choice.Choice{{ID: "docs_exist", Label: "Docs", Kind: choice.KindBool}},
		map[string]string{"a": "frontend >= 6", "b": "docs_exist >= 1"})

	err := Validate(reg)
	if err == nil {
		t.Fatal("comparing a bool choice against a number should be rejected")
	}
	if !strings.Contains(err.Error(), "docs_exist") {
		t.Errorf("error should name the choice, got %q", err)
	}
}

func TestLabelForUnreachableLevelIsRejected(t *testing.T) {
	reg := build(t,
		[]axis.Axis{{ID: "frontend", Label: "Frontend", Levels: []axis.Level{{At: 0, Label: "Low"}, {At: 7, Label: "Stale"}}}},
		nil,
		map[string]string{"a": "frontend >= 6"})

	err := Validate(reg)
	if err == nil {
		t.Fatal("a label for a level templates cannot reach should be rejected")
	}
	if !strings.Contains(err.Error(), "7") {
		t.Errorf("error should name the unreachable level, got %q", err)
	}
}

// A reachable level with no label used to render as a bare number: `auth`
// gained a third level from `auth >= 6` in the security module while axes.yaml
// still named only two, so the wizard offered "None, Required, 6".
func TestReachableLevelWithoutALabelIsRejected(t *testing.T) {
	reg := build(t,
		[]axis.Axis{{ID: "auth", Label: "Auth", Levels: []axis.Level{
			{At: 0, Label: "None"},
			{At: 4, Label: "Required"},
		}}},
		nil,
		map[string]string{"a": "auth >= 4", "b": "auth >= 6"})

	err := Validate(reg)
	if err == nil {
		t.Fatal("a level the templates reach but nothing names should be rejected")
	}
	if !strings.Contains(err.Error(), "6") {
		t.Errorf("error should name the unlabelled level, got %q", err)
	}
}

// The shipped registry must name every level it can reach. This is the test
// that would have caught the bug in the first place.
func TestShippedAxesNameEveryReachableLevel(t *testing.T) {
	reg := loadShipped(t)
	for _, a := range reg.Axes {
		for _, value := range Levels(reg, a.ID) {
			if _, ok := a.Level(value); !ok {
				t.Errorf("axis %q reaches level %d but does not name it", a.ID, value)
			}
		}
	}
}

// Every level must also explain itself, or the wizard shows a name with no
// indication of what picking it does.
func TestShippedLevelsAllHaveHelp(t *testing.T) {
	reg := loadShipped(t)
	for _, a := range reg.Axes {
		for _, l := range a.Levels {
			if strings.TrimSpace(l.Help) == "" {
				t.Errorf("axis %q level %q (%d) has no help text", a.ID, l.Label, l.At)
			}
		}
	}
}

func TestShippedChoicesAllExplainThemselves(t *testing.T) {
	reg := loadShipped(t)
	for _, c := range reg.Choices {
		if strings.TrimSpace(c.Help) == "" {
			t.Errorf("choice %q has no help text", c.ID)
		}
	}
}
