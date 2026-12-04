package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jightning/establish-ai/internal/apply"
)

// maxResultPaths caps how many written paths are listed before summarising
// the rest, so a large scaffold doesn't blow past the terminal height.
const maxResultPaths = 15

// resultScreen is the wizard's last page: what got written, what was left
// alone, and where to look next. The app intercepts every key while this
// screen is current and exits, so Update here is a no-op kept only to
// satisfy Screen honestly and stay safe if it is ever reached directly.
type resultScreen struct {
	result apply.Result
}

func newResultScreen(result apply.Result) *resultScreen {
	return &resultScreen{result: result}
}

func (s *resultScreen) Title() string { return "Done" }

func (s *resultScreen) Help() string { return "press any key to exit" }

func (s *resultScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	return s, nil
}

func (s *resultScreen) View(width, height int) string {
	width = clampMin(width, minWidth)
	height = clampMin(height, minHeight)

	var b strings.Builder
	b.WriteString(titleStyle.Render(fmt.Sprintf(
		"Wrote %d file(s), skipped %d", len(s.result.Written), len(s.result.Skipped),
	)))
	b.WriteString("\n\n")

	if len(s.result.Written) > 0 {
		b.WriteString(labelStyle.Render("Written:"))
		b.WriteByte('\n')
		shown := s.result.Written
		if len(shown) > maxResultPaths {
			shown = shown[:maxResultPaths]
		}
		for _, p := range shown {
			b.WriteString("  " + p + "\n")
		}
		if n := len(s.result.Written) - len(shown); n > 0 {
			b.WriteString(subtleStyle.Render(fmt.Sprintf("  … and %d more\n", n)))
		}
	}

	if len(s.result.Skipped) > 0 {
		b.WriteString("\n")
		b.WriteString(labelStyle.Render("Skipped (already existed):"))
		b.WriteByte('\n')
		for _, p := range s.result.Skipped {
			b.WriteString("  " + p + "\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(subtleStyle.Render("Open the project in your assistant to start. See WORKFLOW.md for setup details."))

	return sizedBox(b.String(), width, height)
}
