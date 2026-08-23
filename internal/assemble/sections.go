package assemble

import (
	"bytes"
	"fmt"
	"strings"
)

// Compose builds a document from an optional pre-rendered base plus ordered
// fragments.
//
// The base exists so a shared file can be a template that modules then extend:
// CLAUDE.md is rendered by core for its project name and section headings, and
// other modules contribute under those headings.
func Compose(base []byte, fragments []Fragment) ([]byte, error) {
	doc := base
	appended := Join(fragments)
	if len(doc) == 0 {
		doc = appended
	} else if len(appended) > 0 {
		doc = append(bytes.TrimRight(doc, " \t\r\n"), append([]byte("\n\n"), appended...)...)
	}

	for _, f := range fragments {
		if f.Section == "" {
			continue
		}
		next, err := apply(doc, f)
		if err != nil {
			return nil, err
		}
		doc = next
	}
	return doc, nil
}

// apply inserts one fragment into its section.
func apply(doc []byte, f Fragment) ([]byte, error) {
	lines := strings.Split(string(doc), "\n")
	start := headingIndex(lines, f.Section)
	if start < 0 {
		return nil, fmt.Errorf("module %s contributes to section %q, which the document does not declare", f.Origin, f.Section)
	}

	end := start + 1
	for end < len(lines) && !isHeading(lines[end]) {
		end++
	}

	body := strings.TrimRight(strings.TrimRight(string(f.Content), " \t\r\n"), "\n")
	if body == "" {
		return doc, nil
	}

	var kept []string
	if f.Replace {
		kept = append(kept, lines[:start+1]...)
		kept = append(kept, "", body, "")
	} else {
		existing := strings.TrimRight(strings.Join(lines[start+1:end], "\n"), " \t\r\n")
		kept = append(kept, lines[:start+1]...)
		if existing != "" {
			kept = append(kept, existing)
		}
		kept = append(kept, body, "")
	}
	kept = append(kept, lines[end:]...)

	return []byte(strings.Join(kept, "\n")), nil
}

// headingIndex finds a level-two heading by its text.
func headingIndex(lines []string, section string) int {
	want := "## " + section
	for i, line := range lines {
		if strings.TrimRight(line, " \t\r") == want {
			return i
		}
	}
	return -1
}

func isHeading(line string) bool {
	return bytes.HasPrefix([]byte(line), []byte("## "))
}
