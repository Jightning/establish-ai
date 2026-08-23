package expr

import "sort"

// UseKind is how a condition refers to an identifier. The registry uses it to
// check that an identifier is used in a way its declaration allows.
type UseKind int

const (
	UseNumber UseKind = iota // axis threshold: frontend >= 6
	UseString                // enum comparison: workflow == "tdd"
	UseSet                   // multi membership: "postgres" in datastores
	UseBool                  // bare bool choice: docs_exist
)

// A Use is one reference to an identifier, with enough detail to validate it
// and to derive the levels and values that are actually reachable.
type Use struct {
	Ident string
	Kind  UseKind
	Num   int // valid when Kind == UseNumber
	Op    CompareOp
	Value string // valid when Kind is UseString or UseSet
}

// Idents returns the sorted, deduplicated set of identifiers referenced by n.
// A nil Node returns an empty slice (never nil).
func Idents(n Node) []string {
	set := map[string]struct{}{}
	for _, u := range Uses(n) {
		set[u.Ident] = struct{}{}
	}

	out := make([]string, 0, len(set))
	for id := range set {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Uses returns every identifier reference in n, in traversal order.
//
// This is the single source for three registry checks: that an identifier
// exists, that it is used as its type allows, and which of its values or
// thresholds any condition can actually distinguish.
func Uses(n Node) []Use {
	var out []Use
	collectUses(n, &out)
	return out
}

func collectUses(n Node, out *[]Use) {
	switch v := n.(type) {
	case nil:
	case *Comparison:
		*out = append(*out, Use{Ident: v.Ident, Kind: UseNumber, Num: v.Value, Op: v.Op})
	case *StringCompare:
		*out = append(*out, Use{Ident: v.Ident, Kind: UseString, Op: v.Op, Value: v.Value})
	case *Membership:
		*out = append(*out, Use{Ident: v.Ident, Kind: UseSet, Value: v.Value})
	case *BoolRef:
		*out = append(*out, Use{Ident: v.Ident, Kind: UseBool})
	case *And:
		collectUses(v.X, out)
		collectUses(v.Y, out)
	case *Or:
		collectUses(v.X, out)
		collectUses(v.Y, out)
	case *Not:
		collectUses(v.X, out)
	}
}
