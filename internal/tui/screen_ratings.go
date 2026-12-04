package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/planview"
	"github.com/jightning/establish-ai/internal/session"
)

// ratingsScreen is the core of the wizard: one selector per registry axis, with
// a panel explaining the focused level and a live preview of the plan.
//
// Axes offer only the levels templates can tell apart, not the raw 0..10 range.
// Every shipped axis has one or two thresholds, so offering eleven positions
// would ask the user to choose between identical outcomes.
//
// This file must never reference a specific axis ID. It iterates
// Registry.Axes and knows nothing about what any of them mean.
type ratingsScreen struct {
	sess *session.Session
	axes []axis.Axis

	focus int
	// action is which button on the bottom row is selected. It starts on
	// Continue, which is what someone wants nearly every time.
	action int

	planErr error
	summary string
	cost    string
}

func newRatingsScreen(sess *session.Session) *ratingsScreen {
	axes, _ := sess.WizardOptions()
	s := &ratingsScreen{sess: sess, axes: axes}
	s.recompute()
	return s
}

func (s *ratingsScreen) Title() string { return "Project needs" }

func (s *ratingsScreen) Help() string {
	return "↑/↓ select · ←/→ or enter change · ctrl+r review · esc back"
}

// actionLabels are the buttons on the bottom row.
func (s *ratingsScreen) actionLabels() []string {
	return []string{"Continue", "Back"}
}

// rowCount is every axis plus the Continue row at the bottom.
//
// Continue is a row rather than a bare key binding so the way forward is
// visible. A wizard that only advances on a keypress nobody mentioned leaves
// people stuck on the first screen.
func (s *ratingsScreen) rowCount() int { return len(s.axes) + 1 }

// onContinue reports whether the cursor is on the Continue row.
func (s *ratingsScreen) onContinue() bool { return s.focus == len(s.axes) }

func (s *ratingsScreen) clampFocus() {
	s.focus = clampInt(s.focus, 0, s.rowCount()-1)
}

// recompute rebuilds the live preview. A plan error is stored rather than
// propagated: the wizard must stay usable even when the current ratings
// produce, say, a conflicting selection.
func (s *ratingsScreen) recompute() {
	p, err := s.sess.Plan()
	s.planErr = err
	if err != nil {
		s.summary, s.cost = "", ""
		return
	}
	s.summary = planview.Summary(p)
	s.cost = planview.ContextCost(p)
}

func (s *ratingsScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}

	s.clampFocus()

	switch key.String() {
	case "up", "k":
		s.focus--
	case "down", "j":
		s.focus++
	case "left", "h":
		if s.onContinue() {
			s.action = clampInt(s.action-1, 0, len(s.actionLabels())-1)
			break
		}
		s.adjust(-1)
	case "right", "l":
		if s.onContinue() {
			s.action = clampInt(s.action+1, 0, len(s.actionLabels())-1)
			break
		}
		s.adjust(1)
	case "enter", " ":
		if s.onContinue() {
			if s.action == 0 {
				return s, navCmd(navAdvance)
			}
			return s, navCmd(navBack)
		}
		s.cycle()
	}

	s.clampFocus()
	return s, nil
}

func (s *ratingsScreen) adjust(delta int) {
	if s.onContinue() {
		return
	}
	s.clampFocus()
	a := s.axes[s.focus]
	next := s.levelIndex(a) + delta
	if next < 0 || next >= len(a.Levels) {
		return
	}
	s.sess.Set(a.ID, a.Levels[next].At)
	s.recompute()
}

// cycle moves to the next level, wrapping at the end.
//
// Enter is a single button, so it has to wrap: without it the last level would
// be a dead end with no way back using the key the footer advertises.
func (s *ratingsScreen) cycle() {
	if s.onContinue() {
		return
	}
	s.clampFocus()

	a := s.axes[s.focus]
	next := (s.levelIndex(a) + 1) % len(a.Levels)
	s.sess.Set(a.ID, a.Levels[next].At)
	s.recompute()
}

// levelIndex returns which of the axis's selectable levels is current.
func (s *ratingsScreen) levelIndex(a axis.Axis) int {
	value := s.sess.Ratings[a.ID]
	index := 0
	for i, level := range a.Levels {
		if value >= level.At {
			index = i
		}
	}
	return index
}

// levelNames lists the axis's level labels in order.
func levelNames(a axis.Axis) []string {
	names := make([]string, 0, len(a.Levels))
	for _, level := range a.Levels {
		names = append(names, level.Label)
	}
	return names
}

func (s *ratingsScreen) View(width, height int) string {
	width = clampMin(width, minWidth)
	height = clampMin(height, minHeight)

	s.clampFocus()

	labelWidth := 0
	for _, a := range s.axes {
		if n := len([]rune(a.Label)); n > labelWidth {
			labelWidth = n
		}
	}
	if max := width / 3; labelWidth > max && max > 0 {
		labelWidth = max
	}

	var rows strings.Builder
	for i, a := range s.axes {
		rows.WriteString(renderSegments(a.Label, labelWidth, levelNames(a), s.levelIndex(a), i == s.focus))
		rows.WriteByte('\n')
	}

	rows.WriteByte('\n')
	rows.WriteString(renderActions(s.actionLabels(), s.action, s.onContinue()))
	rows.WriteString("\n\n")
	if s.planErr != nil {
		rows.WriteString(errorStyle.Render("plan error: " + s.planErr.Error()))
	} else {
		rows.WriteString(renderSummary(s.summary, s.cost))
	}

	return sizedBox(splitColumns(rows.String(), renderPanel(s.panel(), panelWidth(width)), width, height), width, height)
}

// panel explains the focused axis and what its current level changes.
func (s *ratingsScreen) panel() []panelBlock {
	if s.onContinue() {
		if s.action == 0 {
			return []panelBlock{
				{text: "Continue", style: panelHeadStyle},
				{text: "Review the exact list of files before anything is written.", style: panelStyle},
			}
		}
		return []panelBlock{
			{text: "Back", style: panelHeadStyle},
			{text: "Return to assistant and project settings.", style: panelStyle},
		}
	}
	if s.focus < 0 || s.focus >= len(s.axes) {
		return nil
	}
	a := s.axes[s.focus]

	blocks := []panelBlock{
		{text: a.Label, style: panelHeadStyle},
		{text: a.Help, style: panelStyle},
	}

	level := a.Levels[s.levelIndex(a)]
	blocks = append(blocks,
		panelBlock{text: level.Label, style: selectedStyle},
		panelBlock{text: level.Help, style: panelStyle})
	return blocks
}
