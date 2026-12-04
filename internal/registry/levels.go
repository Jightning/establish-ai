package registry

import (
	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/expr"
)

// Levels returns the values of an axis that templates can actually tell apart.
//
// An axis offers 0..10, but conditions only ever compare against a handful of
// thresholds. Values between two thresholds select exactly the same modules, so
// offering all eleven would ask the user to pick between identical outcomes.
// The wizard shows one position per group instead.
//
// With the single condition `frontend >= 6`, values 0..5 behave alike and 6..10
// behave alike, giving two levels: 0 and 6. Adding `frontend >= 9` later makes
// it three, with no edit to axes.yaml.
func Levels(reg *Registry, axisID string) []int {
	return levelsForUses(numericUses(reg, axisID))
}

func levelsForUses(uses []expr.Use) []int {
	if len(uses) == 0 {
		return nil
	}

	var levels []int
	var prev []bool
	for v := axis.Min; v <= axis.Max; v++ {
		sig := signature(uses, v)
		if prev == nil || !sameSignature(prev, sig) {
			levels = append(levels, v)
		}
		prev = sig
	}
	return levels
}

// numericUses collects every threshold comparison made against one axis.
func numericUses(reg *Registry, axisID string) []expr.Use {
	var uses []expr.Use
	for _, m := range reg.Modules {
		for _, u := range expr.Uses(m.When) {
			if u.Kind == expr.UseNumber && u.Ident == axisID {
				uses = append(uses, u)
			}
		}
	}
	return uses
}

// signature is how a candidate value answers every threshold on its axis. Two
// values with the same signature are indistinguishable to every template.
func signature(uses []expr.Use, v int) []bool {
	sig := make([]bool, len(uses))
	for i, u := range uses {
		sig[i] = compare(v, u.Op, u.Num)
	}
	return sig
}

func sameSignature(a, b []bool) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func compare(got int, op expr.CompareOp, want int) bool {
	switch op {
	case expr.OpGE:
		return got >= want
	case expr.OpLE:
		return got <= want
	case expr.OpGT:
		return got > want
	case expr.OpLT:
		return got < want
	case expr.OpEQ:
		return got == want
	case expr.OpNE:
		return got != want
	default:
		return false
	}
}
