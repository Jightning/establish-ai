// Package choice defines the non-numeric inputs a project is configured with,
// and the selections a user makes against them.
//
// Choices are data: they come from choices.yaml, never from Go source. No
// package in this program names a specific choice, exactly as none names a
// specific axis.
//
// A choice answers a question a rating cannot. "Are the docs already written"
// is a yes or no, and "which languages does this project use" is a set. Forcing
// either onto a 0..10 slider would offer positions that change nothing.
package choice

import (
	"fmt"
	"sort"
	"strings"
)

// Kind is the shape of a choice's value.
type Kind string

const (
	KindBool  Kind = "bool"  // a toggle
	KindEnum  Kind = "enum"  // exactly one of Values
	KindMulti Kind = "multi" // any subset of Values
)

// A Choice is one configurable input, such as "which languages".
type Choice struct {
	ID     string
	Label  string
	Help   string
	Kind   Kind
	Values []Value  // enum and multi only
	Bool   bool     // default for KindBool
	Enum   string   // default for KindEnum
	Multi  []string // default for KindMulti

	// Group sorts choices into wizard pages. Empty means GroupBasic.
	//
	// Stack lists are long and mean nothing to someone who has not chosen a
	// stack yet, so they sit behind Advanced rather than in the first thing a
	// new user sees.
	Group string

	// Detect seeds this choice from the target directory before the wizard
	// opens. It sets a starting value the user can still change, which is why
	// it does not compromise the pipeline's purity: detection is an input, the
	// same as the project name defaulting to the directory name.
	Detect *Detector
}

// Wizard pages a choice can belong to.
const (
	GroupBasic    = "basic"
	GroupAdvanced = "advanced"
	GroupPlatform = "platform"
)

// A Value is one option of an enum or multi choice.
type Value struct {
	ID    string
	Label string
	// Help says what picking this value changes.
	Help string
}

// A Detector seeds a bool choice by looking at the target directory.
type Detector struct {
	// AnyFileExists is true when at least one of these project-relative paths
	// exists and is not empty.
	AnyFileExists []string
}

// Page returns the choice's wizard page, defaulting to basic.
func (c Choice) Page() string {
	if c.Group == "" {
		return GroupBasic
	}
	return c.Group
}

// ValueIDs returns the value identifiers, which is what conditions compare
// against.
func (c Choice) ValueIDs() []string {
	ids := make([]string, 0, len(c.Values))
	for _, v := range c.Values {
		ids = append(ids, v.ID)
	}
	return ids
}

// Value returns the value with the given ID.
func (c Choice) Value(id string) (Value, bool) {
	for _, v := range c.Values {
		if v.ID == id {
			return v, true
		}
	}
	return Value{}, false
}

// LabelFor returns a value's display label, falling back to its ID.
func (c Choice) LabelFor(id string) string {
	if v, ok := c.Value(id); ok && v.Label != "" {
		return v.Label
	}
	return id
}

// Selections maps choice ID to the user's answer. The dynamic type is bool for
// KindBool, string for KindEnum, and []string for KindMulti.
type Selections map[string]any

// Validate reports whether the choice is well formed.
func (c Choice) Validate() error {
	if strings.TrimSpace(c.ID) == "" {
		return fmt.Errorf("choice has no id")
	}
	if strings.TrimSpace(c.Label) == "" {
		return fmt.Errorf("choice %q has no label", c.ID)
	}

	switch c.Kind {
	case KindBool:
		if len(c.Values) > 0 {
			return fmt.Errorf("choice %q is a bool and cannot declare values", c.ID)
		}
	case KindEnum, KindMulti:
		if len(c.Values) == 0 {
			return fmt.Errorf("choice %q is a %s and must declare values", c.ID, c.Kind)
		}
		if dup := firstDuplicate(c.ValueIDs()); dup != "" {
			return fmt.Errorf("choice %q lists value %q twice", c.ID, dup)
		}
	default:
		return fmt.Errorf("choice %q has unknown type %q", c.ID, c.Kind)
	}

	if c.Detect != nil && c.Kind != KindBool {
		return fmt.Errorf("choice %q declares a detector, which only applies to a bool", c.ID)
	}
	if p := c.Page(); p != GroupBasic && p != GroupAdvanced && p != GroupPlatform {
		return fmt.Errorf("choice %q has unknown group %q", c.ID, p)
	}
	if c.Kind == KindEnum && c.Enum != "" && !contains(c.ValueIDs(), c.Enum) {
		return fmt.Errorf("choice %q defaults to %q, which is not one of its values", c.ID, c.Enum)
	}
	for _, v := range c.Multi {
		if !contains(c.ValueIDs(), v) {
			return fmt.Errorf("choice %q defaults to %q, which is not one of its values", c.ID, v)
		}
	}
	return nil
}

// Default returns the choice's starting value.
//
// An enum with no declared default takes its first value. A choice always has
// some answer, so the wizard is valid on first render.
func (c Choice) Default() any {
	switch c.Kind {
	case KindBool:
		return c.Bool
	case KindEnum:
		if c.Enum == "" {
			return c.Values[0].ID
		}
		return c.Enum
	default:
		return append([]string(nil), c.Multi...)
	}
}

// Defaults builds the starting selections for a set of choices.
func Defaults(cs []Choice) Selections {
	s := make(Selections, len(cs))
	for _, c := range cs {
		s[c.ID] = c.Default()
	}
	return s
}

// IDs returns the choice identifiers in declaration order.
func IDs(cs []Choice) []string {
	ids := make([]string, 0, len(cs))
	for _, c := range cs {
		ids = append(ids, c.ID)
	}
	return ids
}

// Merge overlays user-supplied choices onto the built-in set, replacing by ID
// in place and appending anything new. Same rule as axes.
func Merge(base, overlay []Choice) []Choice {
	merged := make([]Choice, len(base))
	copy(merged, base)

	index := make(map[string]int, len(merged))
	for i, c := range merged {
		index[c.ID] = i
	}
	for _, c := range overlay {
		if i, ok := index[c.ID]; ok {
			merged[i] = c
			continue
		}
		index[c.ID] = len(merged)
		merged = append(merged, c)
	}
	return merged
}

// Normalize returns selections restricted to the known choices, filling in
// defaults for anything absent and discarding values a choice does not declare.
//
// Unknown keys are dropped rather than rejected, matching axis.Normalize: a
// profile saved before a choice was renamed should still scaffold a project.
// Callers that need to report the difference use Unknown.
func Normalize(cs []Choice, in Selections) Selections {
	out := Defaults(cs)
	for _, c := range cs {
		v, ok := in[c.ID]
		if !ok {
			continue
		}
		if coerced, ok := c.coerce(v); ok {
			out[c.ID] = coerced
		}
	}
	return out
}

// coerce converts a decoded YAML value into the choice's own type, reporting
// whether it was usable at all.
func (c Choice) coerce(v any) (any, bool) {
	switch c.Kind {
	case KindBool:
		b, ok := v.(bool)
		return b, ok

	case KindEnum:
		s, ok := v.(string)
		if !ok || !contains(c.ValueIDs(), s) {
			return nil, false
		}
		return s, true

	default:
		items, ok := toStrings(v)
		if !ok {
			return nil, false
		}
		kept := make([]string, 0, len(items))
		for _, item := range items {
			if contains(c.ValueIDs(), item) && !contains(kept, item) {
				kept = append(kept, item)
			}
		}
		return kept, true
	}
}

// Unknown returns selection keys that do not correspond to a known choice,
// sorted. Callers surface these as warnings, never as errors.
func Unknown(cs []Choice, in Selections) []string {
	known := make(map[string]bool, len(cs))
	for _, c := range cs {
		known[c.ID] = true
	}
	var extra []string
	for k := range in {
		if !known[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	return extra
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func firstDuplicate(list []string) string {
	seen := make(map[string]bool, len(list))
	for _, v := range list {
		if seen[v] {
			return v
		}
		seen[v] = true
	}
	return ""
}

// toStrings accepts the shapes YAML produces for a list of strings.
func toStrings(v any) ([]string, bool) {
	switch t := v.(type) {
	case []string:
		return t, true
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	default:
		return nil, false
	}
}
