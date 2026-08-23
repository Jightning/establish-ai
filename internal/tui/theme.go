// theme.go is the only file in this package that names a colour. Every other
// file reaches styling through the values and helpers defined here, so the
// wizard's look can be changed in one place.
package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jightning/establish-ai/internal/plan"
)

// Adaptive colours so the wizard stays legible on both light and dark
// terminal backgrounds.
var (
	colorFg     = lipgloss.AdaptiveColor{Light: "#1a1a1a", Dark: "#e6e6e6"}
	colorSubtle = lipgloss.AdaptiveColor{Light: "#6b6b6b", Dark: "#9a9a9a"}
	// Teal, not green: green, amber, red and grey already carry plan status
	// meanings, and an accent that collided with "create" would be misread.
	// Measured contrast is 5.40 on white and 9.68 on #1e1e1e.
	colorAccent    = lipgloss.AdaptiveColor{Light: "#00767d", Dark: "#5fd7d7"}
	colorCreate    = lipgloss.AdaptiveColor{Light: "#0a7a0a", Dark: "#5fd75f"}
	colorOverwrite = lipgloss.AdaptiveColor{Light: "#a06000", Dark: "#ffaf5f"}
	colorSkip      = lipgloss.AdaptiveColor{Light: "#767676", Dark: "#8a8a8a"}
	colorConflict  = lipgloss.AdaptiveColor{Light: "#af0000", Dark: "#ff5f5f"}
)

// Base styles shared across screens.
var (
	titleStyle      = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	headerStyle     = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	footerStyle     = lipgloss.NewStyle().Foreground(colorSubtle)
	labelStyle      = lipgloss.NewStyle().Foreground(colorFg)
	subtleStyle     = lipgloss.NewStyle().Foreground(colorSubtle)
	errorStyle      = lipgloss.NewStyle().Bold(true).Foreground(colorConflict)
	focusedStyle    = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	cursorStyle     = lipgloss.NewStyle().Reverse(true)
	selectedStyle   = lipgloss.NewStyle().Bold(true).Foreground(colorAccent)
	chosenStyle     = lipgloss.NewStyle().Foreground(colorFg)
	panelStyle      = lipgloss.NewStyle().Foreground(colorSubtle)
	panelHeadStyle  = lipgloss.NewStyle().Bold(true).Foreground(colorFg)
	costStyle       = lipgloss.NewStyle().Foreground(colorOverwrite)
	sliderFillStyle = lipgloss.NewStyle().Foreground(colorAccent)
)

// planStyler colours a planview line by the action's status. It implements
// planview.Styler.
func planStyler(status plan.Status, text string) string {
	switch status {
	case plan.StatusCreate:
		return lipgloss.NewStyle().Foreground(colorCreate).Render(text)
	case plan.StatusOverwrite:
		return lipgloss.NewStyle().Foreground(colorOverwrite).Render(text)
	case plan.StatusSkipExisting:
		return lipgloss.NewStyle().Foreground(colorSkip).Render(text)
	case plan.StatusConflict:
		return lipgloss.NewStyle().Bold(true).Foreground(colorConflict).Render(text)
	default:
		return text
	}
}

// renderSegments draws a row as its options laid out side by side, with the
// selected one marked.
//
// Showing every option at once is the point: the earlier version printed dots
// and one value, so the alternatives were invisible until you pressed a key.
func renderSegments(label string, labelWidth int, options []string, selected int, focused bool) string {
	marker := "  "
	name := labelStyle.Render(fmt.Sprintf("%-*s", labelWidth, label))
	if focused {
		marker = focusedStyle.Render("› ")
		name = focusedStyle.Render(fmt.Sprintf("%-*s", labelWidth, label))
	}

	parts := make([]string, 0, len(options))
	for i, opt := range options {
		switch {
		case i == selected && focused:
			parts = append(parts, selectedStyle.Render("‹"+opt+"›"))
		case i == selected:
			parts = append(parts, chosenStyle.Render(" "+opt+" "))
		default:
			parts = append(parts, subtleStyle.Render(" "+opt+" "))
		}
	}
	// Each option already carries its own surrounding space, so joining with
	// another one wastes a column per option. That matters: three levels plus a
	// long axis label is what overflows first.
	return marker + name + " " + strings.Join(parts, "")
}

// renderToggle draws a yes/no row.
func renderToggle(label string, labelWidth int, on, focused bool) string {
	options := []string{"no", "yes"}
	selected := 0
	if on {
		selected = 1
	}
	return renderSegments(label, labelWidth, options, selected, focused)
}

// renderCheckbox draws one value of a multi choice.
func renderCheckbox(label string, width int, on, focused bool) string {
	box := subtleStyle.Render("[ ]")
	if on {
		box = selectedStyle.Render("[x]")
	}

	text := labelStyle.Render(label)
	if focused {
		text = focusedStyle.Render(label)
	}

	cell := box + " " + text
	if pad := width - 4 - len([]rune(label)); pad > 0 {
		cell += strings.Repeat(" ", pad)
	}
	return cell
}

// renderActions draws the row of buttons that ends a screen.
//
// Continue comes first and is where the cursor lands, because moving forward is
// what someone wants nearly every time. Back is next to it so the way out is
// visible rather than something you have to know about.
func renderActions(labels []string, selected int, active bool) string {
	parts := make([]string, 0, len(labels))
	for i, label := range labels {
		switch {
		case active && i == selected:
			parts = append(parts, focusedStyle.Render("[ "+label+" ]"))
		default:
			parts = append(parts, subtleStyle.Render("[ "+label+" ]"))
		}
	}

	marker := "  "
	if active {
		marker = focusedStyle.Render("› ")
	}
	return marker + strings.Join(parts, "  ")
}
