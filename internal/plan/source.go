package plan

import (
	"fmt"
	"io/fs"

	"github.com/jightning/establish-ai/internal/assemble"
	"github.com/jightning/establish-ai/internal/render"
)

// LiteralSource copies a payload file verbatim.
type LiteralSource struct {
	FS   fs.FS
	Path string
	// Origin names the owning module, for error messages.
	Origin string
}

// Content implements Source.
func (s LiteralSource) Content(render.Context) ([]byte, error) {
	data, err := fs.ReadFile(s.FS, s.Path)
	if err != nil {
		return nil, fmt.Errorf("module %s: reading %s: %w", s.Origin, s.Path, err)
	}
	return data, nil
}

// TemplateSource executes a payload file as a Go template.
type TemplateSource struct {
	FS     fs.FS
	Path   string
	Origin string
}

// Content implements Source.
func (s TemplateSource) Content(ctx render.Context) ([]byte, error) {
	data, err := fs.ReadFile(s.FS, s.Path)
	if err != nil {
		return nil, fmt.Errorf("module %s: reading %s: %w", s.Origin, s.Path, err)
	}
	out, err := render.Execute(s.Origin+"/"+s.Path, data, ctx)
	if err != nil {
		return nil, fmt.Errorf("module %s: %w", s.Origin, err)
	}
	return out, nil
}

// AssembledSource concatenates ordered fragments from one or more modules.
type AssembledSource struct {
	// Base is an optional document the fragments extend, such as a rendered
	// CLAUDE.md whose headings the fragments contribute under.
	Base  Source
	Parts []FragmentPart
}

// A FragmentPart is one contribution to an assembled file, already ordered.
type FragmentPart struct {
	FS      fs.FS
	Path    string
	Origin  string
	Order   int
	Section string
	Replace bool
}

// Content implements Source.
func (s AssembledSource) Content(ctx render.Context) ([]byte, error) {
	var base []byte
	if s.Base != nil {
		var err error
		base, err = s.Base.Content(ctx)
		if err != nil {
			return nil, err
		}
	}

	fragments := make([]assemble.Fragment, 0, len(s.Parts))
	for _, p := range s.Parts {
		data, err := fs.ReadFile(p.FS, p.Path)
		if err != nil {
			return nil, fmt.Errorf("module %s: reading fragment %s: %w", p.Origin, p.Path, err)
		}
		fragments = append(fragments, assemble.Fragment{
			Origin:  p.Origin,
			Content: data,
			Section: p.Section,
			Replace: p.Replace,
		})
	}
	return assemble.Compose(base, fragments)
}
