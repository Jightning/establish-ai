package expr

// Env resolves the identifiers a condition refers to.
//
// Ratings and choices reach evaluation through this one interface, so the two
// input kinds cannot drift apart: there is a single place that decides what an
// identifier means.
type Env interface {
	// Number returns an axis value. An unknown axis is 0.
	Number(id string) int
	// String returns an enum choice's selected value. An unknown choice is "".
	String(id string) string
	// Bool returns a bool choice. An unknown choice is false.
	Bool(id string) bool
	// Has reports whether a multi choice contains value.
	Has(id, value string) bool
}

// emptyEnv answers every lookup as unset.
type emptyEnv struct{}

func (emptyEnv) Number(string) int       { return 0 }
func (emptyEnv) String(string) string    { return "" }
func (emptyEnv) Bool(string) bool        { return false }
func (emptyEnv) Has(string, string) bool { return false }

// Ratings adapts a plain axis map to Env, for callers that have no choices.
type Ratings map[string]int

func (r Ratings) Number(id string) int    { return r[id] }
func (r Ratings) String(string) string    { return "" }
func (r Ratings) Bool(string) bool        { return false }
func (r Ratings) Has(string, string) bool { return false }

// Eval evaluates n against env. A nil Node evaluates to true.
//
// A nil Env is valid and reads as unset throughout: axes are 0, choices are
// empty. Callers checking a condition in isolation rely on this.
func Eval(n Node, env Env) bool {
	if env == nil {
		env = emptyEnv{}
	}
	switch v := n.(type) {
	case nil:
		return true

	case *Comparison:
		return compareInts(env.Number(v.Ident), v.Op, v.Value)

	case *StringCompare:
		if v.Op == OpNE {
			return env.String(v.Ident) != v.Value
		}
		return env.String(v.Ident) == v.Value

	case *Membership:
		return env.Has(v.Ident, v.Value)

	case *BoolRef:
		return env.Bool(v.Ident)

	case *And:
		return Eval(v.X, env) && Eval(v.Y, env)

	case *Or:
		return Eval(v.X, env) || Eval(v.Y, env)

	case *Not:
		return !Eval(v.X, env)

	default:
		return false
	}
}

func compareInts(got int, op CompareOp, want int) bool {
	switch op {
	case OpGE:
		return got >= want
	case OpLE:
		return got <= want
	case OpGT:
		return got > want
	case OpLT:
		return got < want
	case OpEQ:
		return got == want
	case OpNE:
		return got != want
	default:
		return false
	}
}
