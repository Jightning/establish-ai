package apply

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jightning/establish-ai/internal/plan"
	"github.com/jightning/establish-ai/internal/render"
)

// staticSource returns fixed bytes; failingSource always errors. Together they
// let these tests exercise apply without a template filesystem.
type staticSource struct{ data string }

func (s staticSource) Content(render.Context) ([]byte, error) { return []byte(s.data), nil }

type failingSource struct{}

func (failingSource) Content(render.Context) ([]byte, error) {
	return nil, errors.New("simulated generation failure")
}

func newPlan(target string, actions ...plan.Action) *plan.Plan {
	return &plan.Plan{Target: target, Actions: actions}
}

func TestExecuteWritesFiles(t *testing.T) {
	target := t.TempDir()
	p := newPlan(target,
		plan.Action{Path: "CLAUDE.md", Status: plan.StatusCreate, Source: staticSource{"hello"}},
		plan.Action{Path: "docs/idea.md", Status: plan.StatusCreate, Source: staticSource{"idea"}},
	)

	result, err := Execute(p)
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(result.Written) != 2 {
		t.Fatalf("wrote %d files, want 2", len(result.Written))
	}

	got, err := os.ReadFile(filepath.Join(target, "docs", "idea.md"))
	if err != nil {
		t.Fatalf("reading generated file: %v", err)
	}
	if string(got) != "idea" {
		t.Fatalf("content = %q, want %q", got, "idea")
	}
}

// Skipping is the default for existing files. Getting this wrong would destroy
// a user's work, so it is asserted directly rather than inferred from status.
func TestExecuteNeverTouchesSkippedFiles(t *testing.T) {
	target := t.TempDir()
	existing := filepath.Join(target, "CLAUDE.md")
	if err := os.WriteFile(existing, []byte("ORIGINAL"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := newPlan(target,
		plan.Action{Path: "CLAUDE.md", Status: plan.StatusSkipExisting, Source: staticSource{"REPLACED"}},
	)
	result, err := Execute(p)
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(result.Written) != 0 {
		t.Fatalf("wrote %v, want nothing", result.Written)
	}

	got, _ := os.ReadFile(existing)
	if string(got) != "ORIGINAL" {
		t.Fatalf("existing file was modified: %q", got)
	}
}

func TestExecuteOverwritesWhenForced(t *testing.T) {
	target := t.TempDir()
	existing := filepath.Join(target, "CLAUDE.md")
	if err := os.WriteFile(existing, []byte("ORIGINAL"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := newPlan(target,
		plan.Action{Path: "CLAUDE.md", Status: plan.StatusOverwrite, Source: staticSource{"REPLACED"}},
	)
	if _, err := Execute(p); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}

	got, _ := os.ReadFile(existing)
	if string(got) != "REPLACED" {
		t.Fatalf("content = %q, want REPLACED", got)
	}
}

// The staging design exists so a failure part-way through leaves nothing
// behind. This asserts that promise directly.
func TestExecuteLeavesTargetCleanOnFailure(t *testing.T) {
	target := t.TempDir()
	p := newPlan(target,
		plan.Action{Path: "good.md", Status: plan.StatusCreate, Source: staticSource{"ok"}},
		plan.Action{Path: "bad.md", Status: plan.StatusCreate, Source: failingSource{}},
	)

	if _, err := Execute(p); err == nil {
		t.Fatal("Execute succeeded, want error")
	}

	entries, err := os.ReadDir(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("target directory is not empty after failure: %v", names)
	}
}

func TestExecuteRefusesConflictedPlan(t *testing.T) {
	target := t.TempDir()
	p := newPlan(target,
		plan.Action{Path: "CLAUDE.md", Status: plan.StatusConflict},
		plan.Action{Path: "ok.md", Status: plan.StatusCreate, Source: staticSource{"ok"}},
	)

	if _, err := Execute(p); err == nil {
		t.Fatal("Execute succeeded on a conflicted plan, want error")
	}
	if _, err := os.Stat(filepath.Join(target, "ok.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a conflicted plan wrote files")
	}
}
