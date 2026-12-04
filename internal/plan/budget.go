package plan

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"

	"github.com/jightning/establish-ai/internal/module"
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

// checkContextBudget refuses a selection whose CLAUDE.md would be too long.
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

// contextFileTokens is roughly what the instruction document adds to every
// request.
//
// It is counted because the document is injected on every message exactly like
// a skill description is. Leaving it out made the settings that only change its
// wording, such as autonomy and testing, look free when they are not.
func contextFileTokens(a Action) int {
	src, ok := a.Source.(AssembledSource)
	if !ok {
		return 0
	}

	chars := 0
	if base, ok := src.Base.(TemplateSource); ok {
		chars += charCount(base.FS, base.Path)
	}
	for _, part := range src.Parts {
		chars += charCount(part.FS, part.Path)
	}
	return chars / 4
}

func charCount(root fs.FS, path string) int {
	data, err := fs.ReadFile(root, path)
	if err != nil {
		return 0
	}
	return len(bytes.TrimRight(data, " \t\r\n"))
}
