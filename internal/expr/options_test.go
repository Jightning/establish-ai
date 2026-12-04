package expr

import (
	"reflect"
	"testing"
)

func TestUsesForSetRemovesInactiveBranches(t *testing.T) {
	condition, err := Parse(`("claude" in assistants and tooling >= 5) or (not ("claude" in assistants) and "go" in languages) or docs_lookup`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		claude bool
		want   []string
	}{{false, []string{"languages", "docs_lookup"}}, {true, []string{"tooling", "docs_lookup"}}} {
		var got []string
		for _, use := range UsesForSet(condition, "assistants", func(string) bool { return tc.claude }) {
			got = append(got, use.Ident)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Claude selected %v: got %v, want %v", tc.claude, got, tc.want)
		}
	}
}
