package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// A panelBlock is one styled paragraph of the side panel.
//
// Blocks carry their style rather than arriving pre-rendered because wrapping
// has to happen first: styling a whole paragraph and then splitting it puts the
// colour start on the first line and the reset on the last, leaving every line
// between them in the terminal's default foreground.
type panelBlock struct {
	text  string
	style lipgloss.Style
}

// renderPanel wraps each block to width and styles the resulting lines.
func renderPanel(blocks []panelBlock, width int) []string {
	var out []string
	for _, b := range blocks {
		if strings.TrimSpace(b.text) == "" {
			continue
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		for _, line := range wrapLines(b.text, width) {
			out = append(out, b.style.Render(line))
		}
	}
	return out
}

// panelWidth is how wide the side panel is for a given screen width, or 0 when
// the screen is too narrow to split.
func panelWidth(width int) int {
	w := width / 3
	if w > 44 {
		w = 44
	}
	if width < 72 || w < 18 {
		return 0
	}
	return w
}

// splitColumns lays out a body and a side panel next to each other.
//
// The panel is what makes a choice legible: the list says what the options are,
// and the panel says what the focused one actually changes. On a narrow
// terminal the panel moves underneath rather than being truncated into
// uselessness.
func splitColumns(left string, rightLines []string, width, height int) string {
	const gap = 3
	pw := panelWidth(width)

	if pw == 0 {
		return strings.TrimRight(left, "\n") + "\n\n" + strings.Join(rightLines, "\n")
	}

	leftWidth := width - pw - gap
	leftLines := strings.Split(strings.TrimRight(left, "\n"), "\n")

	rows := len(leftLines)
	if len(rightLines) > rows {
		rows = len(rightLines)
	}
	if rows > height {
		rows = height
	}

	var out strings.Builder
	for i := 0; i < rows; i++ {
		l, r := "", ""
		if i < len(leftLines) {
			l = leftLines[i]
		}
		if i < len(rightLines) {
			r = rightLines[i]
		}
		out.WriteString(padVisible(truncateVisible(l, leftWidth), leftWidth))
		out.WriteString(strings.Repeat(" ", gap))
		out.WriteString(r)
		out.WriteByte('\n')
	}
	return out.String()
}

// wrapLines hard-wraps plain text to width, preserving blank-line breaks.
func wrapLines(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range strings.Fields(para) {
			switch {
			case line == "":
				line = word
			case len(line)+1+len(word) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// truncateVisible cuts a line to width, counting only visible characters and
// keeping escape sequences intact so colour never leaks past the cut.
func truncateVisible(s string, width int) string {
	if visibleLen(s) <= width {
		return s
	}
	var b strings.Builder
	n, inEscape := 0, false
	for _, r := range s {
		switch {
		case r == '\x1b':
			inEscape = true
			b.WriteRune(r)
		case inEscape:
			b.WriteRune(r)
			if r == 'm' {
				inEscape = false
			}
		default:
			if n >= width-1 {
				b.WriteString("\x1b[0m…")
				return b.String()
			}
			b.WriteRune(r)
			n++
		}
	}
	return b.String()
}

// padVisible pads to width, ignoring ANSI escape sequences when measuring.
func padVisible(s string, width int) string {
	if n := visibleLen(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

func visibleLen(s string) int {
	n, inEscape := 0, false
	for _, r := range s {
		switch {
		case r == '\x1b':
			inEscape = true
		case inEscape:
			if r == 'm' {
				inEscape = false
			}
		default:
			n++
		}
	}
	return n
}

// renderSummary draws the live plan summary under a screen's controls.
//
// The module list grows as templates are added, so it is wrapped rather than
// left to overflow into the description panel.
func renderSummary(modules, summary, cost, work string, width int) string {
	var b strings.Builder
	for i, line := range wrapLines("modules: "+strings.TrimSpace(modules), width) {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(subtleStyle.Render(line))
	}
	if summary != "" {
		b.WriteByte('\n')
		b.WriteString(subtleStyle.Render(summary))
	}
	if cost != "" {
		b.WriteString(subtleStyle.Render(" · "))
		b.WriteString(costStyle.Render(cost))
	}
	if work != "" {
		b.WriteString(subtleStyle.Render(" · " + work))
	}
	return b.String()
}
