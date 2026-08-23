// Package module defines a template module: one directory containing a
// manifest and the files it contributes to a scaffolded project.
package module

import (
	"io/fs"

	"github.com/jightning/establish-ai/internal/expr"
)

// A CopyRule places a file or directory into the project verbatim.
//
// Copied files are never templated. Skills and config files routinely contain
// literal "{{" sequences that must survive untouched.
type CopyRule struct {
	Source string
	Target string
}

// A RenderRule executes a source file as a Go text/template.
type RenderRule struct {
	Source string
	Target string
}

// A FragmentRule contributes an ordered section to a shared target file.
//
// This is the mechanism behind assembled CLAUDE.md and PROMPTS.md files. It is
// deliberately the only composition primitive: any file that several modules
// need to contribute to uses it, with no per-file special casing anywhere.
type FragmentRule struct {
	Target string
	Source string
	Order  int
	// Section names a heading in the target document. Empty appends to the end.
	Section string
	// Replace substitutes the section's body rather than adding to it.
	Replace bool
}

// ContextFileTarget is the file injected into every request, and the caps that
// keep it small.
//
// It is named here for the same reason SettingsTarget is: this one file has a
// cost the others do not. Every line is re-read on every request, so an
// unbudgeted CLAUDE.md silently taxes the whole project. The caps make growth
// an error rather than a slow drift back to the 150-line version.
const (
	// AGENTS.md is the canonical instruction file, mirrored to wherever each
	// assistant looks. Assistants disagree about the filename but not about the
	// content, so the document is built once and copied.
	ContextFileTarget        = "AGENTS.md"
	MaxContextLinesPerModule = 8
	MaxContextLines          = 50
)

// SettingsTarget is the file every settings block contributes to.
//
// It is fixed rather than per-rule: modules contribute to the project's Claude
// Code settings, and a second JSON merge target has never been needed. Making
// it configurable would add a knob with no caller.
const SettingsTarget = ".claude/settings.json"

// A SettingsRule contributes one JSON object to the project's settings.
//
// Settings cannot use the fragment mechanism because JSON objects do not
// concatenate. They are merged instead, which is what MergedJSONSource does.
type SettingsRule struct {
	Value map[string]any
}

// A MirrorRule writes an already-planned file to a second path.
//
// It exists because every coding assistant reads its instructions from a
// different filename while wanting the same content. Mirroring shares the
// source, so the copies cannot drift from the original.
type MirrorRule struct {
	Source string
	Target string
}

// A Module is one unit of template content plus the condition under which it
// applies.
type Module struct {
	ID          string
	Name        string
	Description string

	// When is the parsed selection condition. A nil When means "always apply".
	When expr.Node
	// WhenSource is the original condition text, shown in the preview so the
	// user can see why a module was selected.
	WhenSource string

	Priority  int
	Requires  []string
	Conflicts []string

	Copy      []CopyRule
	Render    []RenderRule
	Fragments []FragmentRule
	Settings  []SettingsRule
	Mirror    []MirrorRule

	// Keep names files that would otherwise be dropped once mirrored.
	//
	// The instruction document is assembled once and copied to wherever each
	// assistant reads it. If every copy has a home, the original is scaffolding
	// rather than output, and leaving it behind means two files saying the same
	// thing. Keeping it is opt-in.
	Keep []string

	// Effort is how much work this module's guidance causes per task, as a
	// signed weight: -1 lighter, 0 typical, +1 heavier.
	//
	// It is declared rather than measured. Running a full test suite costs far
	// more than the two tokens its wording adds to the instruction file, and
	// that difference is real but not countable from here. A qualitative label
	// is honest; a fabricated token figure would not be.
	Effort int

	// Enables names the Claude Code plugins this module turns on. Whether a
	// plugin is vendored as skill files or declared in settings is decided by
	// the generated skills manifest, never stated here.
	Enables []string

	// Root exposes the module's payload files, rooted at its directory.
	Root fs.FS
	// Origin describes where the module was loaded from, for diagnostics.
	Origin string
}

// Matches reports whether the module applies to the given inputs.
func (m Module) Matches(env expr.Env) bool {
	return expr.Eval(m.When, env)
}

// Condition renders the module's condition for display.
func (m Module) Condition() string {
	if m.When == nil {
		return "always"
	}
	return m.WhenSource
}

// SourcePaths returns every payload path the manifest references, so the
// registry can verify each one exists before the module is ever selected.
func (m Module) SourcePaths() []string {
	paths := make([]string, 0, len(m.Copy)+len(m.Render)+len(m.Fragments))
	for _, r := range m.Copy {
		paths = append(paths, r.Source)
	}
	for _, r := range m.Render {
		paths = append(paths, r.Source)
	}
	for _, r := range m.Fragments {
		paths = append(paths, r.Source)
	}
	return paths
}
