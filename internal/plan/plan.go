// Package plan turns selected modules into an inspectable list of file writes.
//
// A Plan is a value. Building one performs no writes and reads nothing from the
// target directory, so the preview pane, --dry-run and the real run all share a
// single code path and differ only in whether apply runs afterwards.
package plan

import (
	"sort"

	"github.com/jightning/establish-ai/internal/render"
)

// Kind describes how an action's content is produced. It exists for display;
// behaviour lives in the Source.
type Kind string

const (
	KindCopy     Kind = "copy"
	KindRender   Kind = "render"
	KindAssemble Kind = "assemble"
	KindSettings Kind = "settings"
	KindMirror   Kind = "mirror"
)

// Status is what will happen to the target path. It is set by Validate, which
// is the only stage that looks at the target directory.
type Status string

const (
	// StatusUnknown means Validate has not run yet.
	StatusUnknown Status = ""
	// StatusCreate means the path is free and will be written.
	StatusCreate Status = "create"
	// StatusSkipExisting means the path exists and will be left alone.
	StatusSkipExisting Status = "skip"
	// StatusOverwrite means the path exists and --force was given.
	StatusOverwrite Status = "overwrite"
	// StatusConflict means two modules claim the same path. Applying is refused.
	StatusConflict Status = "conflict"
)

// A Source produces the bytes for one action.
//
// This interface is the extension point that keeps apply from growing: a new
// kind of generated output is a new Source implementation and nothing else.
type Source interface {
	Content(ctx render.Context) ([]byte, error)
}

// An Action is a single file to write.
type Action struct {
	// Path is project-relative and already validated for containment.
	Path   string
	Kind   Kind
	Source Source
	Status Status
	// SkillPayload marks upstream skill files whose scripts retain execution support.
	SkillPayload bool
	// Owners lists the module IDs that contributed to this path, in order.
	Owners []string
	// Detail carries a human-readable note for the preview, such as a conflict
	// explanation.
	Detail string
}

// A Plan is the complete, ordered set of writes for one run.
type Plan struct {
	Target  string
	Modules []string
	Actions []Action
	Context render.Context
	// ContextTokens is roughly what the enabled plugins add to every request.
	//
	// Shown in the preview because it is the cost that never stops being paid,
	// and the one thing a person cannot weigh without a number in front of them.
	ContextTokens int
	// Effort is the summed work weight of the selected modules. Negative asks
	// for less work per task, positive for more.
	Effort int
}

// HasConflicts reports whether any action cannot be applied.
func (p Plan) HasConflicts() bool {
	for _, a := range p.Actions {
		if a.Status == StatusConflict {
			return true
		}
	}
	return false
}

// Counts summarises actions by status, for the result screen.
func (p Plan) Counts() map[Status]int {
	counts := make(map[Status]int, 4)
	for _, a := range p.Actions {
		counts[a.Status]++
	}
	return counts
}

// Writable returns the actions that will actually be written.
func (p Plan) Writable() []Action {
	var out []Action
	for _, a := range p.Actions {
		if a.Status == StatusCreate || a.Status == StatusOverwrite {
			out = append(out, a)
		}
	}
	return out
}

// sortActions orders actions by path so the preview and the applied result are
// stable across runs.
func sortActions(actions []Action) {
	sort.SliceStable(actions, func(i, j int) bool {
		return actions[i].Path < actions[j].Path
	})
}
