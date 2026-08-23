package expr

import "testing"

// testEnv is a hand-built environment covering all four identifier kinds.
type testEnv struct {
	nums  map[string]int
	strs  map[string]string
	bools map[string]bool
	sets  map[string][]string
}

func (e testEnv) Number(id string) int    { return e.nums[id] }
func (e testEnv) String(id string) string { return e.strs[id] }
func (e testEnv) Bool(id string) bool     { return e.bools[id] }
func (e testEnv) Has(id, value string) bool {
	for _, v := range e.sets[id] {
		if v == value {
			return true
		}
	}
	return false
}

func env() testEnv {
	return testEnv{
		nums:  map[string]int{"frontend": 6},
		strs:  map[string]string{"workflow": "superpowers"},
		bools: map[string]bool{"docs_exist": true},
		sets:  map[string][]string{"languages": {"go", "typescript"}},
	}
}

func TestEvalChoiceForms(t *testing.T) {
	tests := []struct {
		expr string
		want bool
	}{
		{`workflow == "superpowers"`, true},
		{`workflow == "minimal"`, false},
		{`workflow != "minimal"`, true},
		{`docs_exist`, true},
		{`not docs_exist`, false},
		{`"go" in languages`, true},
		{`"rust" in languages`, false},
		{`not ("rust" in languages)`, true},
		{`"go" in languages and frontend >= 6`, true},
		{`"go" in languages and workflow == "minimal"`, false},
		{`docs_exist or "rust" in languages`, true},
		{`missing_choice`, false},
		{`"x" in missing_set`, false},
	}

	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			n, err := Parse(tt.expr)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.expr, err)
			}
			if got := Eval(n, env()); got != tt.want {
				t.Errorf("Eval(%q) = %v, want %v", tt.expr, got, tt.want)
			}
		})
	}
}

func TestParseRejectsMalformedChoiceForms(t *testing.T) {
	for _, src := range []string{
		`"postgres" datastores`,  // missing in
		`"postgres" in`,          // missing identifier
		`workflow >= "standard"`, // ordering a string
		`"unterminated in x`,     // unterminated literal
		`in languages`,           // in with no left side
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("Parse(%q) should have failed", src)
		}
	}
}

func TestUsesReportsKindAndValue(t *testing.T) {
	n, err := Parse(`frontend >= 6 and "go" in languages and workflow == "tdd" and docs_exist`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	uses := Uses(n)
	if len(uses) != 4 {
		t.Fatalf("Uses returned %d entries, want 4", len(uses))
	}

	byIdent := map[string]Use{}
	for _, u := range uses {
		byIdent[u.Ident] = u
	}
	if u := byIdent["frontend"]; u.Kind != UseNumber || u.Num != 6 {
		t.Errorf("frontend = %+v, want UseNumber 6", u)
	}
	if u := byIdent["languages"]; u.Kind != UseSet || u.Value != "go" {
		t.Errorf("languages = %+v, want UseSet go", u)
	}
	if u := byIdent["workflow"]; u.Kind != UseString || u.Value != "tdd" {
		t.Errorf("workflow = %+v, want UseString tdd", u)
	}
	if u := byIdent["docs_exist"]; u.Kind != UseBool {
		t.Errorf("docs_exist = %+v, want UseBool", u)
	}
}

// A condition must survive a round trip through String, or the preview would
// show something that does not mean what was written.
func TestStringRoundTripWithChoices(t *testing.T) {
	for _, src := range []string{
		`frontend >= 6`,
		`workflow == "superpowers"`,
		`"go" in languages`,
		`docs_exist`,
		`not docs_exist`,
		`"go" in languages and frontend >= 6`,
	} {
		n, err := Parse(src)
		if err != nil {
			t.Fatalf("Parse(%q): %v", src, err)
		}
		again, err := Parse(String(n))
		if err != nil {
			t.Fatalf("reparse(%q -> %q): %v", src, String(n), err)
		}
		if String(again) != String(n) {
			t.Errorf("round trip changed %q into %q", String(n), String(again))
		}
	}
}
