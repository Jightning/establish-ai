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

	focus int
	// action is which button on the bottom row is selected. It starts on
	// Continue, which is what someone wants nearly every time.
	action int

	planErr error
	modules string
	summary string
	cost    string
	work    string
}

func newRatingsScreen(sess *session.Session) *ratingsScreen {
	s := &ratingsScreen{sess: sess}
	s.recompute()
	return s
}

func (s *ratingsScreen) Title() string { return "Ratings" }

func (s *ratingsScreen) Help() string {
	return "↑/↓ select · ←/→ or enter change · esc back"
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
func (s *ratingsScreen) rowCount() int { return len(s.axes()) + 1 }

// onContinue reports whether the cursor is on the Continue row.
func (s *ratingsScreen) onContinue() bool { return s.focus == len(s.axes()) }

func (s *ratingsScreen) axes() []axis.Axis {
	if s.sess == nil || s.sess.Registry == nil {
		return nil
	}
	return s.sess.Registry.Axes
}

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
		s.modules, s.summary, s.cost, s.work = "", "", "", ""
		return
	}
	s.modules = planview.Modules(p)
	s.summary = planview.Summary(p)
	s.cost = planview.ContextCost(p)
	s.work = planview.WorkProfile(p)
}

func (s *ratingsScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}

	axes := s.axes()
	if len(axes) == 0 {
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
	axes := s.axes()
	if len(axes) == 0 || s.onContinue() {
		return
	}
	s.clampFocus()
	s.sess.StepAxis(axes[s.focus].ID, delta)
	s.recompute()
}

// cycle moves to the next level, wrapping at the end.
//
// Enter is a single button, so it has to wrap: without it the last level would
// be a dead end with no way back using the key the footer advertises.
func (s *ratingsScreen) cycle() {
	axes := s.axes()
	if len(axes) == 0 || s.onContinue() {
		return
	}
	s.clampFocus()

	a := axes[s.focus]
	levels := s.sess.Levels(a.ID)
	if len(levels) == 0 {
		return
	}
	next := (s.levelIndex(a, levels) + 1) % len(levels)
	s.sess.Set(a.ID, levels[next])
	s.recompute()
}

// levelIndex returns which of the axis's selectable levels is current.
func (s *ratingsScreen) levelIndex(a axis.Axis, levels []int) int {
	value := s.sess.Ratings[a.ID]
	index := 0
	for i, v := range levels {
		if value >= v {
			index = i
		}
	}
	return index
}

// levelNames lists the axis's level labels in order.
func levelNames(a axis.Axis, levels []int) []string {
	names := make([]string, 0, len(levels))
	for _, v := range levels {
		if l, ok := a.Level(v); ok {
			names = append(names, l.Label)
			continue
		}
		names = append(names, "?")
	}
	return names
}

func (s *ratingsScreen) View(width, height int) string {
	width = clampMin(width, minWidth)
	height = clampMin(height, minHeight)

	axes := s.axes()
	if len(axes) == 0 {
		return sizedBox(errorStyle.Render("The registry defines no axes; nothing to rate."), width, height)
	}
	s.clampFocus()

	labelWidth := 0
	for _, a := range axes {
		if n := len([]rune(a.Label)); n > labelWidth {
			labelWidth = n
		}
	}
	if max := width / 3; labelWidth > max && max > 0 {
		labelWidth = max
	}

	var rows strings.Builder
	for i, a := range axes {
		levels := s.sess.Levels(a.ID)
		rows.WriteString(renderSegments(a.Label, labelWidth, levelNames(a, levels), s.levelIndex(a, levels), i == s.focus))
		rows.WriteByte('\n')
	}

	rows.WriteByte('\n')
	rows.WriteString(renderActions(s.actionLabels(), s.action, s.onContinue()))
	rows.WriteString("\n\n")
	if s.planErr != nil {
		rows.WriteString(errorStyle.Render("plan error: " + s.planErr.Error()))
	} else {
		rows.WriteString(renderSummary(s.modules, s.summary, s.cost, s.work, width-panelWidth(width)-3))
	}

	return sizedBox(splitColumns(rows.String(), renderPanel(s.panel(), panelWidth(width)), width, height), width, height)
}

// panel explains the focused axis and what its current level changes.
func (s *ratingsScreen) panel() []panelBlock {
	axes := s.axes()
	if s.onContinue() {
		if s.action == 0 {
			return []panelBlock{
				{text: "Continue", style: panelHeadStyle},
				{text: "Review the exact list of files before anything is written.", style: panelStyle},
			}
		}
		return []panelBlock{
			{text: "Back", style: panelHeadStyle},
			{text: "Return to the project name and directory. Nothing you have set here is lost.", style: panelStyle},
		}
	}
	if s.focus < 0 || s.focus >= len(axes) {
		return nil
	}
	a := axes[s.focus]

	blocks := []panelBlock{
		{text: a.Label, style: panelHeadStyle},
		{text: a.Help, style: panelStyle},
	}

	levels := s.sess.Levels(a.ID)
	if index := s.levelIndex(a, levels); index < len(levels) {
		if l, ok := a.Level(levels[index]); ok {
			blocks = append(blocks,
				panelBlock{text: l.Label, style: selectedStyle},
				panelBlock{text: l.Help, style: panelStyle})
		}
	}
	return blocks
}
