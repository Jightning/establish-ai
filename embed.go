// Package establish-ai exposes the built-in template registry compiled into the
// binary.
//
// This file exists at the module root because go:embed cannot reach upward out
// of a package directory, and the templates are deliberately kept at the top
// level where they are easy to browse and edit.
package establish

import (
	"embed"
	"io/fs"
)

// The all: prefix includes files whose names begin with "." or "_", which
// go:embed would otherwise silently skip.
//
//go:embed all:templates
var embedded embed.FS

// Templates returns the built-in registry rooted at the templates directory.
func Templates() fs.FS {
	sub, err := fs.Sub(embedded, "templates")
	if err != nil {
		// Unreachable: the embedded tree is fixed at compile time.
		panic("establish-ai: embedded templates are missing: " + err.Error())
	}
	return sub
}
