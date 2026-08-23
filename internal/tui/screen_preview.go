package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jightning/establish-ai/internal/plan"
	"github.com/jightning/establish-ai/internal/planview"
	"github.com/jightning/establish-ai/internal/session"
)

// previewScreen shows the full plan before anything is written. It shares
// planview with --dry-run so the two can never disagree about what a run
// will do.
type previewScreen struct {
	sess *session.Session

	plan    plan.Plan
	planErr error

	scroll   int
	applyErr error
}

func newPreviewScreen(sess *session.Session) *previewScreen {
	s := &previewScreen{sess: sess}
	s.plan, s.planErr = sess.Plan()
	return s
}

func (s *previewScreen) Title() string { return "Preview" }

func (s *previewScreen) Help() string {
	if s.planErr == nil && s.plan.HasConflicts() {
		return "↑/↓/pgup/pgdn scroll · esc back — resolve conflicts before generating"
	}
	return "↑/↓/pgup/pgdn scroll · enter generate · esc back"
}

func (s *previewScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}

	switch key.String() {
	case "up", "k":
		s.scroll--
	case "down", "j":
		s.scroll++
	case "pgup":
		s.scroll -= 10
	case "pgdown":
		s.scroll += 10
	case "enter":
		return s.generate()
	}

	if s.scroll < 0 {
		s.scroll = 0
	}
	return s, nil
}

// generate applies the plan synchronously (writing files is fast) and either
// reports an inline error or hands the result up to the app.
func (s *previewScreen) generate() (Screen, tea.Cmd) {
	if s.planErr != nil || s.plan.HasConflicts() {
		return s, nil
	}
	p := s.plan
	result, err := s.sess.Apply(&p)
	if err != nil {
		s.applyErr = err
		return s, nil
	}
	return s, func() tea.Msg { return applyDoneMsg{result: result} }
}

func (s *previewScreen) View(width, height int) string {
	width = clampMin(width, minWidth)
	height = clampMin(height, minHeight)

	if s.planErr != nil {
		return sizedBox(errorStyle.Render("plan error: "+s.planErr.Error()), width, height)
	}

	var body strings.Builder
	body.WriteString(titleStyle.Render("Modules"))
	body.WriteByte('\n')
	body.WriteString(planview.Modules(s.plan))
	body.WriteString("\n\n")
	body.WriteString(titleStyle.Render("Files"))
	body.WriteByte('\n')
	body.WriteString(planview.Files(s.plan, planStyler))

	lines := strings.Split(body.String(), "\n")

	var footer []string
	footer = append(footer, labelStyle.Render(planview.Summary(s.plan)))
	if s.plan.HasConflicts() {
		footer = append(footer, errorStyle.Render("conflicts must be resolved before generating; see the ! lines above"))
	}
	if s.applyErr != nil {
		footer = append(footer, errorStyle.Render("apply failed: "+s.applyErr.Error()))
	}

	visible := height - len(footer)
	if visible < 1 {
		visible = 1
	}
	maxScroll := len(lines) - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	scroll := clampInt(s.scroll, 0, maxScroll)

	end := scroll + visible
	if end > len(lines) {
		end = len(lines)
	}
	if end < scroll {
		end = scroll
	}

	out := strings.Join(lines[scroll:end], "\n") + "\n" + strings.Join(footer, "\n")
	return sizedBox(out, width, height)
}
