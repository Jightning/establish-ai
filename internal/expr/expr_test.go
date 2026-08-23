package expr

import (
	"reflect"
	"strings"
	"testing"
)

// --- 1. Eval truth tables -------------------------------------------------

func TestEvalOperators(t *testing.T) {
	tests := []struct {
		expr string
		val  int
		want bool
	}{
		// >=
		{"a >= 5", 4, false},
		{"a >= 5", 5, true},
		{"a >= 5", 6, true},
		// <=
		{"a <= 5", 4, true},
		{"a <= 5", 5, true},
		{"a <= 5", 6, false},
		// >
		{"a > 5", 5, false},
		{"a > 5", 6, true},
		// <
		{"a < 5", 5, false},
		{"a < 5", 4, true},
		// ==
		{"a == 5", 5, true},
		{"a == 5", 4, false},
		// !=
		{"a != 5", 5, false},
		{"a != 5", 4, true},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			n, err := Parse(tt.expr)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.expr, err)
			}
			got := Eval(n, Ratings(map[string]int{"a": tt.val}))
			if got != tt.want {
				t.Errorf("Eval(%q, a=%d) = %v, want %v", tt.expr, tt.val, got, tt.want)
			}
		})
	}
}

func TestEvalMissingIdentIsZero(t *testing.T) {
	n, err := Parse("missing == 0")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !Eval(n, Ratings(map[string]int{})) {
		t.Errorf("missing identifier should be treated as 0")
	}
	if Eval(n, nil) != true {
		t.Errorf("Eval with nil ratings map should still treat idents as 0")
	}
}

func TestEvalNilNodeIsTrue(t *testing.T) {
	if !Eval(nil, Ratings(map[string]int{"a": 0})) {
		t.Errorf("nil Node should evaluate to true")
	}
}

func TestEvalAndOrNot(t *testing.T) {
	tests := []struct {
		expr    string
		ratings map[string]int
		want    bool
	}{
		{"a >= 1 and b >= 1", map[string]int{"a": 1, "b": 1}, true},
		{"a >= 1 and b >= 1", map[string]int{"a": 1, "b": 0}, false},
		{"a >= 1 or b >= 1", map[string]int{"a": 0, "b": 1}, true},
		{"a >= 1 or b >= 1", map[string]int{"a": 0, "b": 0}, false},
		{"not a >= 1", map[string]int{"a": 0}, true},
		{"not a >= 1", map[string]int{"a": 1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			n, err := Parse(tt.expr)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.expr, err)
			}
			if got := Eval(n, Ratings(tt.ratings)); got != tt.want {
				t.Errorf("Eval(%q, %v) = %v, want %v", tt.expr, tt.ratings, got, tt.want)
			}
		})
	}
}

// --- 2. Precedence ---------------------------------------------------------

func TestPrecedenceAndBindsTighterThanOr(t *testing.T) {
	n, err := Parse("a >= 1 or b >= 1 and c >= 1")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	// Structurally this must be Or(a>=1, And(b>=1, c>=1)).
	or, ok := n.(*Or)
	if !ok {
		t.Fatalf("top-level node is %T, want *Or", n)
	}
	if _, ok := or.X.(*Comparison); !ok {
		t.Fatalf("Or.X is %T, want *Comparison", or.X)
	}
	and, ok := or.Y.(*And)
	if !ok {
		t.Fatalf("Or.Y is %T, want *And", or.Y)
	}
	if _, ok := and.X.(*Comparison); !ok {
		t.Fatalf("And.X is %T, want *Comparison", and.X)
	}
	if _, ok := and.Y.(*Comparison); !ok {
		t.Fatalf("And.Y is %T, want *Comparison", and.Y)
	}

	want := "a >= 1 or b >= 1 and c >= 1"
	if got := String(n); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}

	// Explicit grouping that matches the natural precedence should
	// round-trip to the same tree (parens around the `and` are optional).
	n2, err := Parse("a >= 1 or (b >= 1 and c >= 1)")
	if err != nil {
		t.Fatalf("Parse (parenthesised): %v", err)
	}
	if !reflect.DeepEqual(n, n2) {
		t.Errorf("parenthesised form parsed differently:\n  got  %#v\n  want %#v", n2, n)
	}

	// But grouping the other way must produce a genuinely different tree.
	n3, err := Parse("(a >= 1 or b >= 1) and c >= 1")
	if err != nil {
		t.Fatalf("Parse (left grouping): %v", err)
	}
	if reflect.DeepEqual(n, n3) {
		t.Errorf("(a or b) and c should differ from a or (b and c)")
	}
	if _, ok := n3.(*And); !ok {
		t.Fatalf("top-level node of left-grouped form is %T, want *And", n3)
	}
}

// --- 3. not / parens / nesting ---------------------------------------------

func TestNotAndGrouping(t *testing.T) {
	tests := []struct {
		expr    string
		ratings map[string]int
		want    bool
	}{
		{"not (a >= 1)", map[string]int{"a": 0}, true},
		{"not (a >= 1 or b >= 1)", map[string]int{"a": 0, "b": 0}, true},
		{"not (a >= 1 or b >= 1)", map[string]int{"a": 1, "b": 0}, false},
		{"not not a >= 1", map[string]int{"a": 1}, true},
		{"not not a >= 1", map[string]int{"a": 0}, false},
		{"((a >= 1))", map[string]int{"a": 1}, true},
		{"not (not (a >= 1))", map[string]int{"a": 0}, false},
		{"(a >= 1 and b >= 1) or (c >= 1 and d >= 1)", map[string]int{"c": 1, "d": 1}, true},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			n, err := Parse(tt.expr)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.expr, err)
			}
			if got := Eval(n, Ratings(tt.ratings)); got != tt.want {
				t.Errorf("Eval(%q, %v) = %v, want %v", tt.expr, tt.ratings, got, tt.want)
			}
		})
	}
}

func TestNotBindsTighterThanAnd(t *testing.T) {
	// "not a >= 1 and b >= 1" must be (not (a>=1)) and (b>=1), not not(a>=1 and b>=1).
	n, err := Parse("not a >= 1 and b >= 1")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	and, ok := n.(*And)
	if !ok {
		t.Fatalf("top-level node is %T, want *And", n)
	}
	if _, ok := and.X.(*Not); !ok {
		t.Fatalf("And.X is %T, want *Not", and.X)
	}
	if _, ok := and.Y.(*Comparison); !ok {
		t.Fatalf("And.Y is %T, want *Comparison", and.Y)
	}
}

// --- 4. Malformed input: errors, never panics -------------------------------

func TestMalformedInputsReturnErrorsNeverPanic(t *testing.T) {
	bad := []string{
		"frontend >=",
		"frontend 5",
		"(a >= 1",
		"a >= 1 and",
		"()",
		"and",
		"a >= -1",
		"a >= 99999999999999999999",
		"a >= 1 @ b >= 1",
		"a >==1",
		")",
		"a >= 1)",
		"or",
		"not",
		"a >= 1 or",
		"a >= 1 and and b >= 1",
		"a >= 1.5",
		"a=>1",
		"a !== 1",
	}
	for _, expr := range bad {
		t.Run(expr, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("Parse(%q) panicked: %v", expr, r)
				}
			}()
			n, err := Parse(expr)
			if err == nil {
				t.Fatalf("Parse(%q) = %v, nil; want an error", expr, n)
			}
			var pe *ParseError
			if !isParseError(err, &pe) {
				t.Fatalf("Parse(%q) returned non-*ParseError: %T", expr, err)
			}
			if !strings.HasPrefix(err.Error(), "expr: at offset ") {
				t.Errorf("Parse(%q) error %q does not name an offset", expr, err.Error())
			}
		})
	}
}

func isParseError(err error, target **ParseError) bool {
	pe, ok := err.(*ParseError)
	if ok {
		*target = pe
	}
	return ok
}

func TestEmptyInputIsAlwaysTrue(t *testing.T) {
	for _, src := range []string{"", "   ", "\t\n  \t"} {
		n, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse(%q): unexpected error %v", src, err)
		}
		if n != nil {
			t.Fatalf("Parse(%q) = %#v, want nil", src, n)
		}
		if !Eval(n, nil) {
			t.Errorf("Eval(nil, ...) should be true")
		}
	}
}

// --- 5. Idents ---------------------------------------------------------------

func TestIdentsDedupesAndSorts(t *testing.T) {
	n, err := Parse("zeta >= 1 and alpha >= 1 or not (beta >= 1 and alpha >= 1)")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	got := Idents(n)
	want := []string{"alpha", "beta", "zeta"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Idents = %v, want %v", got, want)
	}
}

func TestIdentsNilNodeIsEmptyNotNil(t *testing.T) {
	got := Idents(nil)
	if got == nil {
		t.Fatalf("Idents(nil) = nil, want non-nil empty slice")
	}
	if len(got) != 0 {
		t.Fatalf("Idents(nil) = %v, want empty", got)
	}
}

// --- 6. String -----------------------------------------------------------------

func TestStringNil(t *testing.T) {
	if got := String(nil); got != "" {
		t.Errorf("String(nil) = %q, want \"\"", got)
	}
}

func TestStringRoundTrip(t *testing.T) {
	exprs := []string{
		"a >= 1",
		"a >= 1 and b >= 1",
		"a >= 1 or b >= 1",
		"a >= 1 or b >= 1 and c >= 1",
		"(a >= 1 or b >= 1) and c >= 1",
		"not a >= 1",
		"not (a >= 1 and b >= 1)",
		"not not a >= 1",
		"a-b >= 1",
		"a_b == 0",
	}
	for _, src := range exprs {
		t.Run(src, func(t *testing.T) {
			n1, err := Parse(src)
			if err != nil {
				t.Fatalf("Parse(%q): %v", src, err)
			}
			s := String(n1)
			n2, err := Parse(s)
			if err != nil {
				t.Fatalf("Parse(String(Parse(%q))) = Parse(%q): %v", src, s, err)
			}
			if !reflect.DeepEqual(n1, n2) {
				t.Errorf("round trip mismatch for %q:\n  String()  = %q\n  original  = %#v\n  reparsed  = %#v", src, s, n1, n2)
			}
		})
	}
}

// --- Fuzz --------------------------------------------------------------------

func FuzzParse(f *testing.F) {
	seeds := []string{
		"",
		"   ",
		"a >= 1",
		"a >= 1 and b <= 2",
		"a >= 1 or b >= 1 and c >= 1",
		"not (a >= 1)",
		"not not a >= 1",
		"(a >= 1",
		"a >= 1)",
		"()",
		"and",
		"or",
		"not",
		"a >= -1",
		"a >= 99999999999999999999",
		"a >= 1 @ b >= 1",
		"frontend >=",
		"frontend 5",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, src string) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Parse(%q) panicked: %v", src, r)
			}
		}()

		n, err := Parse(src)
		if err != nil {
			return
		}

		// Any successful parse must survive a String() -> Parse() round trip.
		s := String(n)
		n2, err2 := Parse(s)
		if err2 != nil {
			t.Fatalf("Parse(%q) succeeded but String() = %q failed to reparse: %v", src, s, err2)
		}
		if !reflect.DeepEqual(n, n2) {
			t.Fatalf("round trip mismatch for %q:\n  String()  = %q\n  original  = %#v\n  reparsed  = %#v", src, s, n, n2)
		}
	})
}
