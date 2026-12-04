// Package assemble joins ordered fragments into a single document.
//
// This is the whole of the composition mechanism: AGENTS.md, WORKFLOW.md and any
// other multi-contributor file are produced by the same function.
package assemble

import "bytes"

// A Fragment is one module's contribution to a shared file.
type Fragment struct {
	// Origin identifies the contributing module, for diagnostics.
	Origin  string
	Content []byte
	// Section names the heading this fragment belongs under. Empty means the
	// fragment is appended to the document, which is how WORKFLOW.md works.
	Section string
	// Replace substitutes the section's body instead of adding to it, so a
	// project type can override generic guidance rather than stack another
	// paragraph on top of it.
	Replace bool
}

// Join concatenates fragments in the order given, separated by a blank line.
//
// Each fragment's trailing whitespace is trimmed and exactly one blank line is
// inserted between them, so the result does not depend on whether an author
// happened to leave newlines at the end of their file. The document always ends
// with a single newline.
func Join(fragments []Fragment) []byte {
	var out bytes.Buffer
	for _, f := range fragments {
		if f.Section != "" {
			continue // applied by Compose, once the body exists
		}
		body := bytes.TrimRight(f.Content, " \t\r\n")
		if len(body) == 0 {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n\n")
		}
		out.Write(body)
	}
	if out.Len() > 0 {
		out.WriteByte('\n')
	}
	return out.Bytes()
}
