package session

import (
	"os"
	"path/filepath"

	"github.com/jightning/establish-ai/internal/choice"
)

// detect seeds choices from what is already in the target directory.
//
// This runs once, when the session opens, and only sets starting values the
// user can still change. That is what keeps it clear of the rule that plan
// building never reads the target: detection is an input, exactly like the
// project name defaulting to the directory's own name.
func detect(cs []choice.Choice, target string, into choice.Selections) {
	for _, c := range cs {
		if c.Detect == nil {
			continue
		}
		if anyFileExists(target, c.Detect.AnyFileExists) {
			into[c.ID] = true
		}
	}
}

// anyFileExists reports whether at least one path exists with content.
//
// Emptiness matters: `establish-ai` writes doc stubs itself, and an empty or
// missing file means the thinking has not happened yet.
func anyFileExists(target string, paths []string) bool {
	for _, rel := range paths {
		info, err := os.Stat(filepath.Join(target, rel))
		if err == nil && !info.IsDir() && info.Size() > 0 {
			return true
		}
	}
	return false
}
