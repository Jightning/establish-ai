package safepath

import (
	"errors"
	"path/filepath"
	"testing"
)

// Template manifests are hand-edited files that name their own output paths.
// This is the boundary that keeps a bad manifest from writing outside the
// project, so it is tested exhaustively.
func TestRelRejectsEscapes(t *testing.T) {
	bad := []string{
		"",
		"   ",
		"/etc/passwd",
		"/",
		".",
		"..",
		"../secret",
		"../../.ssh/authorized_keys",
		"a/../../b",
		"./../x",
		"a/b/../../..",
		"foo\x00bar",
	}
	for _, in := range bad {
		t.Run(in, func(t *testing.T) {
			if got, err := Rel(in); err == nil {
				t.Fatalf("Rel(%q) = %q, want error", in, got)
			}
		})
	}
}

func TestRelAcceptsAndCleans(t *testing.T) {
	cases := map[string]string{
		"CLAUDE.md":                    "CLAUDE.md",
		"./CLAUDE.md":                  "CLAUDE.md",
		"docs/idea.md":                 "docs/idea.md",
		"a/b/../c":                     "a/c",
		".claude/skills/x/SKILL.md":    ".claude/skills/x/SKILL.md",
		"nested/deep/../deep/file.txt": "nested/deep/file.txt",
	}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			got, err := Rel(in)
			if err != nil {
				t.Fatalf("Rel(%q) returned error: %v", in, err)
			}
			if got != want {
				t.Fatalf("Rel(%q) = %q, want %q", in, got, want)
			}
		})
	}
}

func TestJoinContainsResult(t *testing.T) {
	root := t.TempDir()

	got, err := Join(root, "docs/idea.md")
	if err != nil {
		t.Fatalf("Join returned error: %v", err)
	}
	want := filepath.Join(root, "docs", "idea.md")
	if got != want {
		t.Fatalf("Join = %q, want %q", got, want)
	}
}

func TestJoinRejectsEscape(t *testing.T) {
	root := t.TempDir()

	for _, in := range []string{"../outside", "../../etc/passwd", "/etc/passwd"} {
		t.Run(in, func(t *testing.T) {
			if _, err := Join(root, in); err == nil {
				t.Fatalf("Join(root, %q) succeeded, want error", in)
			}
		})
	}
}

func TestJoinEscapeIsIdentifiable(t *testing.T) {
	root := t.TempDir()

	_, err := Join(root, "../outside")
	if !errors.Is(err, ErrEscapes) {
		t.Fatalf("error %v does not wrap ErrEscapes", err)
	}
}
