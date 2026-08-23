package doctor

import (
	"fmt"
	"strings"
)

// Render turns a report into the text the command prints.
func Render(r Report) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Comparing this project with %s\n", r.UserSettings)

	if len(r.Duplicated) == 0 && len(r.GlobalOnly) == 0 {
		b.WriteString("\nNothing to report. No machine-wide plugin overlaps this project.\n")
		return b.String()
	}

	if len(r.Duplicated) > 0 {
		b.WriteString("\nEnabled machine-wide and supplied by this project\n")
		b.WriteString("  Loaded twice. Turning these off globally lets each project decide.\n\n")
		for _, f := range r.Duplicated {
			fmt.Fprintf(&b, "  %-28s %s\n", f.Plugin, cost(f.Tokens))
		}
		if r.DuplicatedTokens > 0 {
			fmt.Fprintf(&b, "\n  ~%s tokens paid twice on every request in this project.\n",
				thousands(r.DuplicatedTokens))
		}
	}

	if len(r.GlobalOnly) > 0 {
		b.WriteString("\nEnabled machine-wide but not asked for here\n")
		b.WriteString("  Paid in every project, including ones with no use for them.\n\n")
		for _, f := range r.GlobalOnly {
			fmt.Fprintf(&b, "  %-28s %s\n", f.Plugin, cost(f.Tokens))
		}
	}

	b.WriteString("\nNothing has been changed. Edit enabledPlugins in that file yourself.\n")
	return b.String()
}

func cost(tokens int) string {
	if tokens == 0 {
		return "free until used"
	}
	return "~" + thousands(tokens) + " tokens per request"
}

func thousands(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}
