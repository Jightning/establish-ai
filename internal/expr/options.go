package expr

// UsesForSet returns the references that can still affect a condition after a
// multi-choice selection is fixed. Other choices stay open so the wizard can
// offer options that will matter together, regardless of navigation order.
func UsesForSet(n Node, id string, has func(string) bool) []Use {
	uses, _ := usesForSet(n, id, has)
	return uses
}

type truth int

const (
	never   truth = -1
	unknown truth = 0
	always  truth = 1
)

func usesForSet(n Node, id string, has func(string) bool) ([]Use, truth) {
	switch v := n.(type) {
	case nil:
		return nil, always
	case *Membership:
		if v.Ident == id {
			if has(v.Value) {
				return nil, always
			}
			return nil, never
		}
	case *And:
		return combineUses(v.X, v.Y, id, has, never)
	case *Or:
		return combineUses(v.X, v.Y, id, has, always)
	case *Not:
		uses, value := usesForSet(v.X, id, has)
		return uses, -value
	}
	return Uses(n), unknown
}

func combineUses(x, y Node, id string, has func(string) bool, decisive truth) ([]Use, truth) {
	left, a := usesForSet(x, id, has)
	right, b := usesForSet(y, id, has)
	if a == decisive || b == decisive {
		return nil, decisive
	}
	if a == b && a != unknown {
		return nil, a
	}
	return append(left, right...), unknown
}
