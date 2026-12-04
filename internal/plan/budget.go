package plan

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"

	"github.com/jightning/establish-ai/internal/module"
	"github.com/jightning/establish-ai/internal/render"
)

// Plugin skill metadata is counted by the manifest. This covers files installed
// directly by copy rules before mirrors create a second host's copy.
func copiedSkillTokens(actions []Action) int {
	var chars int
	for _, action := range actions {
		matched, _ := path.Match(".agents/skills/*/SKILL.md", action.Path)
		if !matched {
			continue
		}
		source := action.Source.(LiteralSource)
		data, err := fs.ReadFile(source.FS, source.Path)
		if err != nil || !bytes.HasPrefix(data, []byte("---\n")) {
			continue
		}
		metadata, _, ok := bytes.Cut(data[4:], []byte("\n---"))
		if ok {
			chars += len(metadata)
		}
	}
	return chars / 4
}

// checkContextBudget refuses a selection whose instruction sources exceed the line limit.
//
// The per-module cap is checked at registry load, but modules are individually
// small and collectively unbounded, so the total is only knowable once a
// selection exists. Erroring here means an over-budget combination is reported
// before anything is written, naming who contributed.
func checkContextBudget(a Action) error {
	src, ok := a.Source.(AssembledSource)
	if !ok {
		return nil
	}

	total := 0
	if base, ok := src.Base.(TemplateSource); ok {
		total += lineCount(base.FS, base.Path)
	}
	for _, part := range src.Parts {
		total += lineCount(part.FS, part.Path)
	}

	if total > module.MaxContextLines {
		return fmt.Errorf(
			"%s would be %d lines, over the %d line budget; contributed by %v. Trim a fragment or drop a module",
			a.Path, total, module.MaxContextLines, a.Owners)
	}
	return nil
}

func lineCount(root fs.FS, path string) int {
	data, err := fs.ReadFile(root, path)
	if err != nil {
		return 0
	}
	trimmed := bytes.TrimRight(data, " \t\r\n")
	if len(trimmed) == 0 {
		return 0
	}
	return bytes.Count(trimmed, []byte("\n")) + 1
}

// Estimate the emitted policy rather than counting source markers and sections
// that rendering removes.
func contextFileTokens(a Action, ctx render.Context) (int, error) {
	if a.Source == nil {
		return 0, nil
	}
	data, err := a.Source.Content(ctx)
	if err != nil {
		return 0, fmt.Errorf("estimating context for %s: %w", a.Path, err)
	}
	return len(data) / 4, nil
}
