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

func TestOptionalSectionsKeepCustomContentAndDropEmptySlots(t *testing.T) {
	base := []byte("# Project\n\n## Commands\n<!-- omit-if-empty -->\n\n## Code\n<!-- omit-if-empty -->\n\n## Scope\n- Stay in scope.\n")
	got, err := Compose(base, []Fragment{{Origin: "custom", Section: "Commands", Content: []byte("- Verify with `make check`.")}})
	if err != nil {
		t.Fatal(err)
	}
	want := "# Project\n\n## Commands\n- Verify with `make check`.\n\n## Scope\n- Stay in scope.\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestInlineSectionCanBeReplacedWithoutAddingAHeading(t *testing.T) {
	base := []byte("## Scope\n- Stay in scope.\n\n## Autonomy\n<!-- inline-section -->\n- Old approval rule.\n\n## Testing\n- Run checks.\n")
	got, err := Compose(base, []Fragment{{Origin: "custom", Section: "Autonomy", Replace: true, Content: []byte("- Use the team's approval rule.")}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Stay in scope.", "Use the team's approval rule.", "## Testing"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if !strings.Contains(string(got), "- Stay in scope.\n- Use the team's approval rule.\n\n## Testing") {
		t.Errorf("inline approval should join the preceding bullets without changing section spacing: %q", got)
	}
	for _, unwanted := range []string{"## Autonomy", "<!--", "Old approval rule."} {
		if strings.Contains(string(got), unwanted) {
			t.Errorf("unexpected %q in %q", unwanted, got)
		}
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
