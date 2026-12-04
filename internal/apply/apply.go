// Package apply writes a validated plan to disk.
//
// It is the only package in the program that creates files. Content generation
// lives entirely behind plan.Source, so this package does not grow when new
// kinds of output are added.
package apply

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jightning/establish-ai/internal/plan"
	"github.com/jightning/establish-ai/internal/render"
	"github.com/jightning/establish-ai/internal/safepath"
)

const (
	filePerm   = 0o644
	dirPerm    = 0o755
	scriptPerm = 0o755
)

// Result reports what a run did.
type Result struct {
	Written []string
	Skipped []string
}

// Execute materialises the plan through a staging directory, then moves the
// files into place.
//
// Staging means a failure part-way through content generation — a broken
// template, an unreadable payload — leaves the target directory exactly as it
// was. Nothing enters the project until every byte has been produced
// successfully.
func Execute(p *plan.Plan) (Result, error) {
	var result Result

	if p.HasConflicts() {
		return result, fmt.Errorf("plan has unresolved conflicts; nothing was written")
	}
	for _, a := range p.Actions {
		if a.Status == plan.StatusSkipExisting {
			result.Skipped = append(result.Skipped, a.Path)
		}
	}

	writable := p.Writable()
	if len(writable) == 0 {
		return result, nil
	}

	if err := os.MkdirAll(p.Target, dirPerm); err != nil {
		return result, fmt.Errorf("creating target directory: %w", err)
	}

	// Staging lives inside the target so the commit step is a same-filesystem
	// rename, which is atomic per file.
	staging, err := os.MkdirTemp(p.Target, ".establish-ai-staging-")
	if err != nil {
		return result, fmt.Errorf("creating staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	staged, err := stageAll(writable, staging, p.Context)
	if err != nil {
		return result, err
	}

	result.Written, err = commitAll(staged, p.Target)
	if err != nil {
		return result, err
	}
	return result, nil
}

// stagedFile pairs a materialised temporary file with its destination.
type stagedFile struct {
	temp string
	rel  string
}

// stageAll generates every action's content inside the staging directory.
func stageAll(actions []plan.Action, staging string, ctx render.Context) ([]stagedFile, error) {
	staged := make([]stagedFile, 0, len(actions))
	for _, a := range actions {
		content, err := a.Source.Content(ctx)
		if err != nil {
			return nil, fmt.Errorf("generating %s: %w", a.Path, err)
		}

		temp, err := safepath.Join(staging, a.Path)
		if err != nil {
			return nil, fmt.Errorf("staging %s: %w", a.Path, err)
		}
		if err := os.MkdirAll(filepath.Dir(temp), dirPerm); err != nil {
			return nil, fmt.Errorf("staging %s: %w", a.Path, err)
		}
		permissions := os.FileMode(filePerm)
		// The embedded filesystem has no executable bits. Vendored skills use
		// shebangs for upstream helpers intended to run directly.
		if a.SkillPayload && bytes.HasPrefix(content, []byte("#!")) {
			permissions = scriptPerm
		}
		if err := os.WriteFile(temp, content, permissions); err != nil {
			return nil, fmt.Errorf("staging %s: %w", a.Path, err)
		}
		staged = append(staged, stagedFile{temp: temp, rel: a.Path})
	}
	return staged, nil
}

// commitAll moves staged files into the project.
//
// Every parent directory is created first so the renames themselves are as
// close to unfailable as the filesystem allows. If one does fail, the paths
// already moved are returned alongside the error rather than discarded, so the
// caller can tell the user exactly what landed.
func commitAll(staged []stagedFile, target string) ([]string, error) {
	for _, s := range staged {
		dest, err := safepath.Join(target, s.rel)
		if err != nil {
			return nil, fmt.Errorf("resolving %s: %w", s.rel, err)
		}
		if err := os.MkdirAll(filepath.Dir(dest), dirPerm); err != nil {
			return nil, fmt.Errorf("creating directory for %s: %w", s.rel, err)
		}
	}

	written := make([]string, 0, len(staged))
	for _, s := range staged {
		dest, err := safepath.Join(target, s.rel)
		if err != nil {
			return written, fmt.Errorf("resolving %s: %w", s.rel, err)
		}
		if err := os.Rename(s.temp, dest); err != nil {
			return written, fmt.Errorf("writing %s: %w", s.rel, err)
		}
		written = append(written, s.rel)
	}
	return written, nil
}
