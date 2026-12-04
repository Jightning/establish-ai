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
// AGENTS.md is rendered by core for its project name and section headings, and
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
	return formatSections(doc), nil
}

const (
	optionalSection = "<!-- omit-if-empty -->"
	inlineSection   = "<!-- inline-section -->"
)

// Layout markers let fragments target headings independently of how the
// assembled policy displays those headings.
func formatSections(doc []byte) []byte {
	if !bytes.Contains(doc, []byte(optionalSection)) && !bytes.Contains(doc, []byte(inlineSection)) {
		return doc
	}
	lines := strings.Split(string(doc), "\n")
	kept := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		marker := sectionMarker(lines, i)
		if marker == "" {
			kept = append(kept, lines[i])
			continue
		}
		heading := lines[i]
		i++
		for i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "" {
			i++
		}
		if i+1 == len(lines) || isHeading(lines[i+1]) {
			continue
		}
		if marker == optionalSection {
			kept = append(kept, heading)
		} else if strings.HasPrefix(lines[i+1], "- ") {
			// The removed heading separated two parts of the same list.
			end := len(kept)
			for end > 0 && strings.TrimSpace(kept[end-1]) == "" {
				end--
			}
			if end > 0 && strings.HasPrefix(kept[end-1], "- ") {
				kept = kept[:end]
			}
		}
	}
	return []byte(strings.TrimRight(strings.Join(kept, "\n"), "\n") + "\n")
}

func sectionMarker(lines []string, heading int) string {
	if isHeading(lines[heading]) && heading+1 < len(lines) {
		marker := strings.TrimSpace(lines[heading+1])
		if marker == optionalSection || marker == inlineSection {
			return marker
		}
	}
	return ""
}

// apply inserts one fragment into its section.
func apply(doc []byte, f Fragment) ([]byte, error) {
	lines := strings.Split(string(doc), "\n")
	start := headingIndex(lines, f.Section)
	if start < 0 {
		return nil, fmt.Errorf("module %s contributes to section %q, which the document does not declare", f.Origin, f.Section)
	}

	bodyStart := start + 1
	if sectionMarker(lines, start) != "" {
		bodyStart++
	}
	end := bodyStart
	for end < len(lines) && !isHeading(lines[end]) {
		end++
	}

	body := strings.TrimRight(strings.TrimRight(string(f.Content), " \t\r\n"), "\n")
	if body == "" {
		return doc, nil
	}

	var kept []string
	if f.Replace {
		kept = append(kept, lines[:bodyStart]...)
		kept = append(kept, "", body, "")
	} else {
		existing := strings.TrimRight(strings.Join(lines[bodyStart:end], "\n"), " \t\r\n")
		kept = append(kept, lines[:bodyStart]...)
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
