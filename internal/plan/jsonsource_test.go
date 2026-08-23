package plan

import (
	"strings"
	"testing"
)

func obj(pairs ...any) map[string]any {
	m := map[string]any{}
	for i := 0; i < len(pairs); i += 2 {
		m[pairs[i].(string)] = pairs[i+1]
	}
	return m
}

func TestMergeRecursesIntoObjects(t *testing.T) {
	merged, conflicts := MergeJSON([]JSONPart{
		{Module: "core", Value: obj("permissions", obj("deny", []any{"Read(./.env)"}))},
		{Module: "auth", Value: obj("permissions", obj("allow", []any{"Bash(npm test:*)"}))},
	})
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", conflicts)
	}

	perms := merged["permissions"].(map[string]any)
	if _, ok := perms["deny"]; !ok {
		t.Error("deny was lost when allow merged in")
	}
	if _, ok := perms["allow"]; !ok {
		t.Error("allow was not merged in")
	}
}

func TestMergeUnionsArraysAndKeepsOrder(t *testing.T) {
	merged, conflicts := MergeJSON([]JSONPart{
		{Module: "a", Value: obj("deny", []any{"one", "two"})},
		{Module: "b", Value: obj("deny", []any{"two", "three"})},
	})
	if len(conflicts) != 0 {
		t.Fatalf("unexpected conflicts: %v", conflicts)
	}

	got := merged["deny"].([]any)
	want := []string{"one", "two", "three"}
	if len(got) != len(want) {
		t.Fatalf("deny = %v, want %v", got, want)
	}
	for i, v := range want {
		if got[i] != v {
			t.Errorf("deny[%d] = %v, want %v", i, got[i], v)
		}
	}
}

func TestMergeCollapsesIdenticalScalars(t *testing.T) {
	_, conflicts := MergeJSON([]JSONPart{
		{Module: "a", Value: obj("model", "opus")},
		{Module: "b", Value: obj("model", "opus")},
	})
	if len(conflicts) != 0 {
		t.Errorf("identical scalars should not conflict, got %v", conflicts)
	}
}

// Differing scalars must not be resolved by ordering. Silently taking the last
// writer would make the result depend on module priority, which a template
// author should never have to reason about.
func TestMergeConflictsOnDifferingScalars(t *testing.T) {
	_, conflicts := MergeJSON([]JSONPart{
		{Module: "a", Value: obj("model", "opus")},
		{Module: "b", Value: obj("model", "haiku")},
	})
	if len(conflicts) == 0 {
		t.Fatal("differing scalars should conflict")
	}
	if !strings.Contains(conflicts[0], "model") {
		t.Errorf("conflict should name the key, got %q", conflicts[0])
	}
}

func TestContentIsStableAcrossRuns(t *testing.T) {
	parts := []JSONPart{
		{Module: "z", Value: obj("b", 1, "a", 2)},
		{Module: "a", Value: obj("c", 3)},
	}
	first, err := MergedJSONSource{Parts: parts}.Content(ctxFixture())
	if err != nil {
		t.Fatalf("Content: %v", err)
	}
	second, err := MergedJSONSource{Parts: parts}.Content(ctxFixture())
	if err != nil {
		t.Fatalf("Content: %v", err)
	}
	if string(first) != string(second) {
		t.Error("two runs produced different bytes; a diff would not mean a real change")
	}
	if !strings.Contains(string(first), "\"a\"") {
		t.Errorf("output missing expected key: %s", first)
	}
}
