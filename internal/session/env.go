package session

import (
	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/choice"
)

// env presents a run's ratings and choices as the single environment module
// conditions are evaluated against.
//
// It exists so that selection has one input to reason about. Without it every
// caller would have to decide for itself what an identifier means, and the two
// input kinds would drift.
type env struct {
	ratings   axis.Ratings
	selection choice.Selections
}

func (e env) Number(id string) int { return e.ratings[id] }

func (e env) String(id string) string {
	s, _ := e.selection[id].(string)
	return s
}

func (e env) Bool(id string) bool {
	b, _ := e.selection[id].(bool)
	return b
}

func (e env) Has(id, value string) bool {
	values, _ := e.selection[id].([]string)
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
