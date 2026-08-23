package expr

import "fmt"

// Precedence levels used by String to emit the minimum parentheses needed
// for the output to re-parse to the same tree. Higher binds tighter.
const (
	precOr   = 0
	precAnd  = 1
	precNot  = 2
	precAtom = 3
)

// String renders n back to canonical source form. Used in error messages
// and the TUI preview. A nil Node returns "".
func String(n Node) string {
	if n == nil {
		return ""
	}
	return stringNode(n, 0)
}

// stringNode renders n, wrapping it in parentheses if its own precedence is
// lower than minPrec — the precedence required by the context it sits in.
func stringNode(n Node, minPrec int) string {
	switch v := n.(type) {
	case *Comparison:
		return fmt.Sprintf("%s %s %d", v.Ident, opString(v.Op), v.Value)

	case *StringCompare:
		return fmt.Sprintf("%s %s %q", v.Ident, opString(v.Op), v.Value)

	case *Membership:
		return fmt.Sprintf("%q in %s", v.Value, v.Ident)

	case *BoolRef:
		return v.Ident

	case *Or:
		s := stringNode(v.X, precOr) + " or " + stringNode(v.Y, precOr+1)
		return wrap(s, precOr, minPrec)

	case *And:
		s := stringNode(v.X, precAnd) + " and " + stringNode(v.Y, precAnd+1)
		return wrap(s, precAnd, minPrec)

	case *Not:
		s := "not " + stringNode(v.X, precNot)
		return wrap(s, precNot, minPrec)

	default:
		return ""
	}
}

func wrap(s string, ownPrec, minPrec int) string {
	if ownPrec < minPrec {
		return "(" + s + ")"
	}
	return s
}

func opString(op CompareOp) string {
	switch op {
	case OpGE:
		return ">="
	case OpLE:
		return "<="
	case OpGT:
		return ">"
	case OpLT:
		return "<"
	case OpEQ:
		return "=="
	case OpNE:
		return "!="
	default:
		return "?"
	}
}
