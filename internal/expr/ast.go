package expr

// Node is an opaque parsed condition.
type Node interface{ isNode() }

// CompareOp identifies the operator in a Comparison node.
type CompareOp int

const (
	OpGE CompareOp = iota // >=
	OpLE                  // <=
	OpGT                  // >
	OpLT                  // <
	OpEQ                  // ==
	OpNE                  // !=
)

// Comparison is the leaf of the grammar: `IDENT op NUMBER`.
type Comparison struct {
	Ident string
	Op    CompareOp
	Value int
}

func (*Comparison) isNode() {}

// And is the left-associative conjunction of two operands.
type And struct {
	X, Y Node
}

func (*And) isNode() {}

// Or is the left-associative disjunction of two operands.
type Or struct {
	X, Y Node
}

func (*Or) isNode() {}

// Not negates its operand.
type Not struct {
	X Node
}

func (*Not) isNode() {}

// StringCompare tests an enum choice against a literal: `workflow == "tdd"`.
// Only == and != are valid here; ordering has no meaning for enum values.
type StringCompare struct {
	Ident string
	Op    CompareOp
	Value string
}

func (*StringCompare) isNode() {}

// Membership tests whether a multi choice contains a value:
// `"postgres" in datastores`.
type Membership struct {
	Value string
	Ident string
}

func (*Membership) isNode() {}

// BoolRef is a bare identifier naming a bool choice: `docs_exist`.
//
// Only bool choices may appear bare. An axis written this way is rejected at
// registry load rather than read as "not zero", which would be a trap.
type BoolRef struct {
	Ident string
}

func (*BoolRef) isNode() {}
