package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	establish "github.com/jightning/establish-ai"
	"github.com/jightning/establish-ai/internal/registry"
)

// fakeHome points UserSettingsPath at a settings file we control.
func fakeHome(t *testing.T, settings string) {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if settings != "" {
		if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(settings), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
}

func shipped(t *testing.T) *registry.Registry {
	t.Helper()
	reg, err := registry.Load(establish.Templates(), "")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// A project that vendors a skill and a machine that enables the same plugin pay
// for it twice. Copied skills land under their own names, so the overlap is
// invisible unless they are mapped back to the plugin that supplied them.
func TestVendoredSkillsAreMatchedToTheirPlugin(t *testing.T) {
	fakeHome(t, `{"enabledPlugins": {"superpowers@claude-plugins-official": true}}`)

	target := t.TempDir()
	skills := filepath.Join(target, ".claude", "skills", "brainstorming")
	if err := os.MkdirAll(skills, 0o755); err != nil {
		t.Fatal(err)
	}

	reg := shipped(t)
	r, err := Inspect(reg.Skills, reg.Root, target)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}

	if len(r.Duplicated) != 1 || r.Duplicated[0].Plugin != "superpowers" {
		t.Fatalf("expected superpowers to be reported as duplicated, got %+v", r.Duplicated)
	}
	if r.DuplicatedTokens == 0 {
		t.Error("a duplicated skill set should report what it costs twice")
	}
}

// A plugin switched off machine-wide is not enabled, whatever the key says.
func TestDisabledPluginsAreNotCounted(t *testing.T) {
	fakeHome(t, `{"enabledPlugins": {
		"superpowers@claude-plugins-official": false,
		"context7@claude-plugins-official": true
	}}`)

	reg := shipped(t)
	r, err := Inspect(reg.Skills, reg.Root, t.TempDir())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	for _, f := range r.Duplicated {
		if f.Plugin == "superpowers" {
			t.Error("a plugin set to false is off, not enabled")
		}
	}
	// context7 is a server, so it costs nothing and is not worth reporting.
	for _, f := range r.GlobalOnly {
		if f.Plugin == "context7" {
			t.Error("a server costs nothing until used and should not be flagged")
		}
	}
}

// Plenty of machines have no user settings at all.
func TestMissingUserSettingsIsNotAnError(t *testing.T) {
	fakeHome(t, "")

	reg := shipped(t)
	r, err := Inspect(reg.Skills, reg.Root, t.TempDir())
	if err != nil {
		t.Fatalf("a machine with no settings should not be an error: %v", err)
	}
	if !strings.Contains(Render(r), "Nothing to report") {
		t.Error("with nothing enabled there is nothing to report")
	}
}

// Skills enabled everywhere are paid in projects that have no use for them.
func TestGlobalOnlySkillsAreReported(t *testing.T) {
	fakeHome(t, `{"enabledPlugins": {"claude-md-management@claude-plugins-official": true}}`)

	reg := shipped(t)
	r, err := Inspect(reg.Skills, reg.Root, t.TempDir())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if len(r.GlobalOnly) != 1 || r.GlobalOnly[0].Plugin != "claude-md-management" {
		t.Fatalf("expected the machine-wide skill to be reported, got %+v", r.GlobalOnly)
	}
	if !strings.Contains(Render(r), "not asked for here") {
		t.Error("the report should say why it is being mentioned")
	}
}
