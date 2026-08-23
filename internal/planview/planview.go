// Package planview renders a plan as text.
//
// It is shared by --dry-run and the wizard's preview pane so the two can never
// disagree about what a run will do. Styling is supplied by the caller, which
// keeps this package free of any terminal dependency.
package planview

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jightning/establish-ai/internal/plan"
)

// A Styler decorates one line of output. The plain renderer passes text
// through; the wizard colours it by status.
type Styler func(status plan.Status, text string) string

// Plain is a Styler that applies no decoration.
func Plain(_ plan.Status, text string) string { return text }

// Marker returns the one-character gutter symbol for a status.
//
// Symbols rather than colour alone, so the output stays readable when piped to
// a file or viewed without colour support.
func Marker(s plan.Status) string {
	switch s {
	case plan.StatusCreate:
		return "+"
	case plan.StatusOverwrite:
		return "~"
	case plan.StatusSkipExisting:
		return "="
	case plan.StatusConflict:
		return "!"
	default:
		return "?"
	}
}

// Files renders the action list, one line per file.
func Files(p plan.Plan, style Styler) string {
	if len(p.Actions) == 0 {
		return style(plan.StatusUnknown, "  (no files would be written)")
	}

	width := 0
	for _, a := range p.Actions {
		if len(a.Path) > width {
			width = len(a.Path)
		}
	}

	var b strings.Builder
	for _, a := range p.Actions {
		line := fmt.Sprintf("  %s %-*s  %s", Marker(a.Status), width, a.Path, note(a))
		b.WriteString(style(a.Status, strings.TrimRight(line, " ")))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

// note describes where an action's content comes from, or why it cannot run.
func note(a plan.Action) string {
	if a.Detail != "" {
		return a.Detail
	}
	switch a.Kind {
	case plan.KindAssemble:
		return "assembled from " + strings.Join(a.Owners, " + ")
	default:
		return strings.Join(a.Owners, ", ")
	}
}

// Modules renders the selected module list.
func Modules(p plan.Plan) string {
	if len(p.Modules) == 0 {
		return "  (none)"
	}
	return "  " + strings.Join(p.Modules, ", ")
}

// Summary renders the one-line status tally, e.g. "9 to create, 2 skipped".
func Summary(p plan.Plan) string {
	counts := p.Counts()
	order := []struct {
		status plan.Status
		label  string
	}{
		{plan.StatusCreate, "to create"},
		{plan.StatusOverwrite, "to overwrite"},
		{plan.StatusSkipExisting, "skipped"},
		{plan.StatusConflict, "in conflict"},
	}

	var parts []string
	for _, o := range order {
		if n := counts[o.status]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, o.label))
		}
	}
	if len(parts) == 0 {
		return "nothing to do"
	}
	return strings.Join(parts, ", ")
}

// Ratings renders the axis values in a stable order, for --dry-run output.
func Ratings(r map[string]int) string {
	ids := make([]string, 0, len(r))
	for id := range r {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf("%s=%d", id, r[id]))
	}
	return "  " + strings.Join(parts, "  ")
}

// Report renders the complete plan for non-interactive output.
func Report(p plan.Plan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Target\n  %s\n\n", p.Target)
	fmt.Fprintf(&b, "Ratings\n%s\n\n", Ratings(p.Context.Ratings))
	fmt.Fprintf(&b, "Modules\n%s\n\n", Modules(p))
	fmt.Fprintf(&b, "Files\n%s\n\n", Files(p, Plain))
	fmt.Fprintf(&b, "%s · %s", Summary(p), ContextCost(p))
	if profile := WorkProfile(p); profile != "" {
		fmt.Fprintf(&b, " · %s", profile)
	}
	b.WriteString("\n")
	return b.String()
}

// ContextCost describes what the enabled plugins add to every request.
//
// It is shown next to the file count because the two costs are different in
// kind: files are written once, while this is paid on every message for as long
// as the project exists.
func ContextCost(p plan.Plan) string {
	if p.ContextTokens == 0 {
		return "no always-on context added"
	}
	return fmt.Sprintf("~%s tokens of context per request", thousands(p.ContextTokens))
}

// thousands renders a count with separators, so 1231 reads as 1,231.
func thousands(n int) string {
	s := strconv.Itoa(n)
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

// WorkProfile describes how much work per task the selection asks for.
//
// Deliberately qualitative. Running a full test suite costs far more than the
// wording change that requests it, but how much more depends on the project, so
// a fabricated token figure would be worse than an honest label.
func WorkProfile(p plan.Plan) string {
	switch {
	case p.Effort <= -2:
		return "much less work per task"
	case p.Effort == -1:
		return "less work per task"
	case p.Effort == 1:
		return "more work per task"
	case p.Effort >= 2:
		return "much more work per task"
	default:
		return ""
	}
}
