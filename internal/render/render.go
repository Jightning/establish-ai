// Package render executes template payloads against the project context.
//
// The context is deliberately small and fixed. Templates are given exactly the
// facts about the project and nothing else — no filesystem access, no
// environment, no command execution. Go's text/template offers no such
// primitives by default, and this package adds none.
package render

import (
	"bytes"
	"fmt"
	"text/template"
	"time"
)

// Context is everything a template may reference.
type Context struct {
	ProjectName string
	Target      string
	Ratings     map[string]int
	Modules     []string
	Date        string
	Version     string
}

// NewContext builds a context, filling in the fields derived from the run.
func NewContext(projectName, target, version string, ratings map[string]int, modules []string) Context {
	return Context{
		ProjectName: projectName,
		Target:      target,
		Ratings:     ratings,
		Modules:     modules,
		Date:        time.Now().Format("2006-01-02"),
		Version:     version,
	}
}

// Execute runs src as a template named name.
//
// Missing map keys are an error rather than an empty string, so a template
// referencing an axis that has been renamed fails loudly instead of quietly
// producing a document with a hole in it.
func Execute(name string, src []byte, ctx Context) ([]byte, error) {
	tmpl, err := template.New(name).Option("missingkey=error").Parse(string(src))
	if err != nil {
		return nil, fmt.Errorf("parsing template %s: %w", name, err)
	}

	var out bytes.Buffer
	if err := tmpl.Execute(&out, ctx); err != nil {
		return nil, fmt.Errorf("executing template %s: %w", name, err)
	}
	return out.Bytes(), nil
}

// Check parses src without executing it. The registry uses this to reject a
// malformed template at load time rather than midway through a write.
func Check(name string, src []byte) error {
	_, err := template.New(name).Option("missingkey=error").Parse(string(src))
	if err != nil {
		return fmt.Errorf("parsing template %s: %w", name, err)
	}
	return nil
}
