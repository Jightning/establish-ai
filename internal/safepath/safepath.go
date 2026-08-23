// Package safepath validates that generated paths stay inside the project root.
//
// Every target path in a plan flows through this package. Template manifests are
// user-editable files, so a manifest is untrusted input: a `target:` of
// "../../.ssh/authorized_keys" must be rejected at load time, never written.
package safepath

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ErrEscapes reports a path that would resolve outside the project root.
var ErrEscapes = errors.New("path escapes the project root")

// Rel validates a project-relative target path and returns it in cleaned,
// slash-separated form.
//
// Rejected: empty paths, absolute paths, Windows volume names, any path whose
// cleaned form begins with "..", and paths containing a NUL byte.
func Rel(p string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", errors.New("path is empty")
	}
	if strings.ContainsRune(p, 0) {
		return "", fmt.Errorf("path %q contains a NUL byte", p)
	}
	if filepath.IsAbs(p) || strings.HasPrefix(p, "/") || filepath.VolumeName(p) != "" {
		return "", fmt.Errorf("path %q must be relative to the project root", p)
	}

	// Normalise separators before cleaning so a Windows-style manifest still
	// gets checked as a path rather than a single opaque filename.
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(p)))
	if clean == "." || clean == "/" {
		return "", fmt.Errorf("path %q does not name a file", p)
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%w: %q", ErrEscapes, p)
	}
	return clean, nil
}

// Join resolves rel against root, guaranteeing the result stays inside root.
//
// It re-checks containment after joining rather than trusting Rel alone, so a
// future change to either function cannot silently open an escape.
func Join(root, rel string) (string, error) {
	clean, err := Rel(rel)
	if err != nil {
		return "", err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolving project root %q: %w", root, err)
	}
	joined := filepath.Join(absRoot, filepath.FromSlash(clean))

	within, err := filepath.Rel(absRoot, joined)
	if err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q", ErrEscapes, rel)
	}
	return joined, nil
}
