package plan

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/jightning/establish-ai/internal/safepath"
)

// Validate resolves every action against the target directory and sets Status.
//
// This is the only stage that reads the target. It never writes.
func Validate(p *Plan, force bool) error {
	for i := range p.Actions {
		a := &p.Actions[i]
		if a.Status == StatusConflict {
			continue
		}

		abs, err := safepath.Join(p.Target, a.Path)
		if err != nil {
			return fmt.Errorf("action %s: %w", a.Path, err)
		}
		if err := checkNoSymlinkParents(p.Target, abs); err != nil {
			return fmt.Errorf("action %s: %w", a.Path, err)
		}

		info, err := os.Lstat(abs)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			a.Status = StatusCreate
		case err != nil:
			return fmt.Errorf("inspecting %s: %w", abs, err)
		case info.IsDir():
			a.Status = StatusConflict
			a.Detail = "a directory already exists at this path"
		case force:
			a.Status = StatusOverwrite
		default:
			a.Status = StatusSkipExisting
			a.Detail = "already exists; use --force to overwrite"
		}
	}
	return nil
}

// checkNoSymlinkParents refuses to write through a symlinked directory inside
// the target.
//
// safepath.Join guarantees the textual path stays inside the project, but a
// symlink already on disk — say a .claude directory linked elsewhere — would
// redirect the write at the filesystem level. Refusing is the safe answer; the
// user can remove the link if it was intentional.
func checkNoSymlinkParents(root, abs string) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolving project root: %w", err)
	}
	rel, err := filepath.Rel(absRoot, abs)
	if err != nil {
		return fmt.Errorf("resolving %s against project root: %w", abs, err)
	}

	current := absRoot
	parts := strings.Split(filepath.Dir(rel), string(filepath.Separator))
	for _, part := range parts {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil // nothing below this point exists yet
		}
		if err != nil {
			return fmt.Errorf("inspecting %s: %w", current, err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("refusing to write through symlinked directory %s", current)
		}
	}
	return nil
}
