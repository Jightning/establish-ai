package registry

import (
	"bytes"
	"fmt"
	"io/fs"

	"github.com/jightning/establish-ai/internal/module"
)

// checkContextBudget reports modules that contribute too much to CLAUDE.md.
//
// Checked per module at load, and again in total at plan build, because a
// selection can be over budget while every individual module is under it.
func checkContextBudget(m module.Module) []string {
	var problems []string
	for _, f := range m.Fragments {
		if f.Target != module.ContextFileTarget {
			continue
		}
		n, err := countLines(m.Root, f.Source)
		if err != nil {
			continue // reported as a missing file elsewhere
		}
		if n > module.MaxContextLinesPerModule {
			problems = append(problems, fmt.Sprintf(
				"%s: contributes %d lines to %s, over the %d line limit; %s is read on every request",
				m.Origin, n, module.ContextFileTarget, module.MaxContextLinesPerModule, module.ContextFileTarget))
		}
	}
	return problems
}

func countLines(root fs.FS, path string) (int, error) {
	data, err := fs.ReadFile(root, path)
	if err != nil {
		return 0, err
	}
	trimmed := bytes.TrimRight(data, " \t\r\n")
	if len(trimmed) == 0 {
		return 0, nil
	}
	return bytes.Count(trimmed, []byte("\n")) + 1, nil
}
