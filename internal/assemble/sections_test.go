package assemble

import (
	"strings"
	"testing"
)

const base = `# demo

## Docs
- original docs line

## Code
- original code line
`

func TestAppendAddsUnderTheSection(t *testing.T) {
	got, err := Compose([]byte(base), []Fragment{
		{Origin: "frontend", Section: "Code", Content: []byte("- decide the visual direction first")},
	})
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}

	out := string(got)
	if !strings.Contains(out, "- original code line") {
		t.Error("append removed the original line")
	}
	if !strings.Contains(out, "- decide the visual direction first") {
		t.Error("append did not add the new line")
	}
	if strings.Index(out, "original code line") > strings.Index(out, "decide the visual") {
		t.Error("appended line landed before the original")
	}
}

func TestReplaceSubstitutesTheSectionBody(t *testing.T) {
	got, err := Compose([]byte(base), []Fragment{
		{Origin: "docs", Section: "Docs", Replace: true, Content: []byte("- docs already exist")},
	})
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}

	out := string(got)
	if strings.Contains(out, "original docs line") {
		t.Error("replace left the original body in place")
	}
	if !strings.Contains(out, "- docs already exist") {
		t.Error("replace did not insert the new body")
	}
	if !strings.Contains(out, "original code line") {
		t.Error("replace damaged a section it did not target")
	}
}

func TestUnknownSectionIsAnError(t *testing.T) {
	_, err := Compose([]byte(base), []Fragment{
		{Origin: "stray", Section: "Nonexistent", Content: []byte("- orphan")},
	})
	if err == nil {
		t.Fatal("contributing to an undeclared section should fail")
	}
	if !strings.Contains(err.Error(), "stray") {
		t.Errorf("error should name the module, got %q", err)
	}
}

// Section order comes from the base document, so changing module priorities
// cannot reorder the finished file.
func TestSectionOrderFollowsTheBase(t *testing.T) {
	got, err := Compose([]byte(base), []Fragment{
		{Origin: "b", Section: "Code", Content: []byte("- code addition")},
		{Origin: "a", Section: "Docs", Content: []byte("- docs addition")},
	})
	if err != nil {
		t.Fatalf("Compose: %v", err)
	}
	out := string(got)
	if strings.Index(out, "docs addition") > strings.Index(out, "code addition") {
		t.Error("Docs section should still precede Code")
	}
}
