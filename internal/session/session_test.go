package session_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	establish "github.com/jightning/establish-ai"
	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/registry"
	"github.com/jightning/establish-ai/internal/session"
)

// This is the one end-to-end test: it drives the real embedded templates
// through the real pipeline into a real directory. If the shipped registry is
// broken, or the pipeline stops producing files, this fails.
func newSession(t *testing.T, target string) *session.Session {
	t.Helper()
	reg, err := registry.Load(establish.Templates(), "")
	if err != nil {
		t.Fatalf("loading built-in registry: %v", err)
	}
	s, err := session.New(reg, target)
	if err != nil {
		t.Fatalf("creating session: %v", err)
	}
	return s
}

func TestScaffoldWithDefaultRatings(t *testing.T) {
	target := t.TempDir()
	s := newSession(t, target)

	p, err := s.Plan()
	if err != nil {
		t.Fatalf("building plan: %v", err)
	}
	if p.HasConflicts() {
		t.Fatalf("default ratings produce a conflicted plan: %+v", p.Actions)
	}
	if _, err := s.Apply(&p); err != nil {
		t.Fatalf("applying plan: %v", err)
	}

	// The core module is unconditional, so these exist for any ratings.
	for _, rel := range []string{"AGENTS.md", ".claude/CLAUDE.md", "WORKFLOW.md", ".gitignore", ".claude/settings.json", "docs/idea.md", ".establish-ai.yaml"} {
		if _, err := os.Stat(filepath.Join(target, rel)); err != nil {
			t.Errorf("expected %s to be written: %v", rel, err)
		}
	}
}

// Templates are rendered, not copied verbatim: an unsubstituted action
// delimiter in the output means the render stage was skipped.
func TestRenderedDocsSubstituteProjectName(t *testing.T) {
	target := filepath.Join(t.TempDir(), "my-blog")
	s := newSession(t, target)

	p, err := s.Plan()
	if err != nil {
		t.Fatalf("building plan: %v", err)
	}
	if _, err := s.Apply(&p); err != nil {
		t.Fatalf("applying plan: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(target, "docs", "idea.md"))
	if err != nil {
		t.Fatalf("reading rendered doc: %v", err)
	}
	if !strings.Contains(string(data), "my-blog") {
		t.Errorf("rendered doc does not mention the project name:\n%s", data)
	}
	if strings.Contains(string(data), "{{") {
		t.Errorf("rendered doc still contains template delimiters:\n%s", data)
	}
}

// Ratings must actually change the output. Turning every axis off and then
// fully on should select strictly more modules and write strictly more files.
func TestRatingsChangeSelection(t *testing.T) {
	low := scaffoldAt(t, 0)
	high := scaffoldAt(t, 10)

	if len(high.modules) <= len(low.modules) {
		t.Fatalf("max ratings selected %v, min selected %v; expected more", high.modules, low.modules)
	}
	if len(high.files) <= len(low.files) {
		t.Fatalf("max ratings wrote %d files, min wrote %d; expected more", len(high.files), len(low.files))
	}
}

type scaffoldResult struct {
	modules []string
	files   []string
}

func scaffoldAt(t *testing.T, value int) scaffoldResult {
	t.Helper()
	target := t.TempDir()
	s := newSession(t, target)

	ratings := axis.Ratings{}
	for _, a := range s.Registry.Axes {
		ratings[a.ID] = value
	}
	s.SetRatings(ratings)

	p, err := s.Plan()
	if err != nil {
		t.Fatalf("building plan at rating %d: %v", value, err)
	}
	if p.HasConflicts() {
		t.Fatalf("rating %d produces a conflicted plan", value)
	}
	result, err := s.Apply(&p)
	if err != nil {
		t.Fatalf("applying plan at rating %d: %v", value, err)
	}
	return scaffoldResult{modules: p.Modules, files: result.Written}
}

// A second run over the same directory must be a no-op rather than a
// destructive rewrite.
func TestRerunSkipsEverything(t *testing.T) {
	target := t.TempDir()

	first := newSession(t, target)
	p1, err := first.Plan()
	if err != nil {
		t.Fatalf("first plan: %v", err)
	}
	if _, err := first.Apply(&p1); err != nil {
		t.Fatalf("first apply: %v", err)
	}

	second := newSession(t, target)
	p2, err := second.Plan()
	if err != nil {
		t.Fatalf("second plan: %v", err)
	}
	result, err := second.Apply(&p2)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if len(result.Written) != 0 {
		t.Errorf("re-run rewrote %v, expected everything to be skipped", result.Written)
	}
}
