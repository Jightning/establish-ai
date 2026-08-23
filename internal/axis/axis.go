// Package axis defines the rating dimensions a project is scored on, and the
// ratings a user assigns to them.
//
// Axes are data: they come from axes.yaml, never from Go source. No package in
// this program names a specific axis.
package axis

import (
	"fmt"
	"sort"
	"strings"
)

// Rating bounds. Fixed by design — the condition language and the slider widget
// both assume this range, and widening it is not a config-level change.
const (
	Min = 0
	Max = 10
)

// DefaultValue is used when an axis declares no default of its own.
const DefaultValue = 5

// An Axis is one rating dimension, such as "frontend polish".
type Axis struct {
	ID      string
	Label   string
	Help    string
	Default int
	// Levels names and explains the values the wizard offers.
	//
	// Validated both ways against the levels the registry derives from template
	// conditions: a label for a level nothing can reach is an error, and so is a
	// reachable level with no label. The second check exists because the first
	// alone let an unlabelled level render as a bare number.
	Levels []Level
}

// A Level is one selectable position on an axis.
type Level struct {
	// At is the rating value this level stores.
	At int
	// Label is the short name shown in the selector.
	Label string
	// Help says what choosing it changes, shown when the axis is focused. It is
	// what keeps the wizard usable by someone who has never read the templates.
	Help string
}

// Level returns the level whose value is at, and whether one is declared.
func (a Axis) Level(at int) (Level, bool) {
	for _, l := range a.Levels {
		if l.At == at {
			return l, true
		}
	}
	return Level{}, false
}

// Ratings maps axis ID to the value the user chose.
type Ratings map[string]int

// Validate reports whether the axis is well formed.
func (a Axis) Validate() error {
	if strings.TrimSpace(a.ID) == "" {
		return fmt.Errorf("axis has no id")
	}
	if strings.TrimSpace(a.Label) == "" {
		return fmt.Errorf("axis %q has no label", a.ID)
	}
	if a.Default < Min || a.Default > Max {
		return fmt.Errorf("axis %q default %d is outside %d..%d", a.ID, a.Default, Min, Max)
	}
	return nil
}

// Clamp constrains v to the valid rating range.
func Clamp(v int) int {
	switch {
	case v < Min:
		return Min
	case v > Max:
		return Max
	default:
		return v
	}
}

// Defaults builds the starting ratings for a set of axes.
func Defaults(axes []Axis) Ratings {
	r := make(Ratings, len(axes))
	for _, a := range axes {
		r[a.ID] = Clamp(a.Default)
	}
	return r
}

// IDs returns the axis identifiers in declaration order.
func IDs(axes []Axis) []string {
	ids := make([]string, 0, len(axes))
	for _, a := range axes {
		ids = append(ids, a.ID)
	}
	return ids
}

// Merge overlays user-supplied axes onto the built-in set. An overlay axis with
// an existing ID replaces it in place, keeping the original ordering stable;
// a new ID is appended.
func Merge(base, overlay []Axis) []Axis {
	merged := make([]Axis, len(base))
	copy(merged, base)

	index := make(map[string]int, len(merged))
	for i, a := range merged {
		index[a.ID] = i
	}
	for _, a := range overlay {
		if i, ok := index[a.ID]; ok {
			merged[i] = a
			continue
		}
		index[a.ID] = len(merged)
		merged = append(merged, a)
	}
	return merged
}

// Normalize returns ratings restricted to the known axes, filling in defaults
// for anything absent and clamping everything into range.
//
// Unknown keys are dropped rather than rejected: a saved profile written before
// an axis was renamed should still scaffold a project.
func Normalize(axes []Axis, in Ratings) Ratings {
	out := Defaults(axes)
	for _, a := range axes {
		if v, ok := in[a.ID]; ok {
			out[a.ID] = Clamp(v)
		}
	}
	return out
}

// Unknown returns any rating keys that do not correspond to a known axis,
// sorted. Callers surface these as warnings, never as errors.
func Unknown(axes []Axis, in Ratings) []string {
	known := make(map[string]bool, len(axes))
	for _, a := range axes {
		known[a.ID] = true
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
