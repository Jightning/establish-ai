package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jightning/establish-ai/internal/apply"
	"github.com/jightning/establish-ai/internal/session"
)

// Minimum content area the wizard will attempt to lay out into. Below this,
// rendering still runs (it must never panic) but will look cramped.
const (
	minWidth  = 20
	minHeight = 4
)

// screenKind identifies where a frame sits in the wizard's fixed flow. It is
// bookkeeping local to app.go; the Screen interface itself carries none of
// this so a new screen type can still be dropped in without touching it.
type screenKind int

const (
	kindProject screenKind = iota
	kindRatings
	kindChoices
	kindPreview
	kindResult
)

// frame pairs a live screen with its place in the flow.
type frame struct {
	screen Screen
	kind   screenKind
}

// navKind is emitted by a screen (via a returned tea.Cmd) to ask the app to
// move to another screen.
type navKind int

const (
	navAdvance navKind = iota
	navBack
	navQuit
)

// navMsg is the transition request a screen sends up to the app.
type navMsg struct{ kind navKind }

// navCmd wraps a navKind as a tea.Cmd so a Screen.Update can request a
// transition without knowing anything about the app's routing.
func navCmd(k navKind) tea.Cmd {
	return func() tea.Msg { return navMsg{kind: k} }
}

// applyDoneMsg reports a completed, successful write so the app can move to
// the result screen with the data it needs.
type applyDoneMsg struct{ result apply.Result }

// appModel is the root Bubble Tea model: it owns the screen stack, global key
// handling, and window sizing. It contains no axis- or module-specific
// knowledge of its own.
type appModel struct {
	sess   *session.Session
	width  int
	height int

	stack []frame

	result  apply.Result
	applied bool
	quit    bool
}

func newAppModel(sess *session.Session) *appModel {
	return &appModel{
		sess:  sess,
		stack: []frame{{screen: newProjectScreen(sess), kind: kindProject}},
	}
}

func (m *appModel) Init() tea.Cmd { return nil }

// current returns the active frame. It never returns a nil screen field once
// the model has been constructed via newAppModel, but callers still guard,
// since a zero-value appModel (defensive, should not happen) must not panic.
func (m *appModel) current() frame {
	if len(m.stack) == 0 {
		return frame{}
	}
	return m.stack[len(m.stack)-1]
}

func (m *appModel) push(s Screen, k screenKind) {
	m.stack = append(m.stack, frame{screen: s, kind: k})
}

func (m *appModel) pop() {
	if len(m.stack) > 1 {
		m.stack = m.stack[:len(m.stack)-1]
	}
}

func (m *appModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		// Fall through so the current screen can also react if it wants to.

	case navMsg:
		return m.handleNav(msg)

	case applyDoneMsg:
		m.result = msg.result
		m.applied = true
		m.push(newResultScreen(msg.result), kindResult)
		return m, nil

	case tea.KeyMsg:
		cur := m.current()

		// The result screen exits on any key at all.
		if cur.kind == kindResult {
			m.quit = true
			return m, tea.Quit
		}

		switch msg.String() {
		case "ctrl+r":
			if cur.kind == kindChoices || cur.kind == kindRatings {
				m.push(newPreviewScreen(m.sess), kindPreview)
				return m, nil
			}
		case "ctrl+c":
			m.quit = true
			return m, tea.Quit
		case "q":
			// The project screen owns a text field; "q" must be typeable
			// there instead of quitting.
			if cur.kind != kindProject {
				m.quit = true
				return m, tea.Quit
			}
		case "esc":
			if len(m.stack) > 1 {
				m.pop()
				return m, nil
			}
		}
	}

	cur := m.current()
	if cur.screen == nil {
		return m, nil
	}
	next, cmd := cur.screen.Update(msg)
	m.stack[len(m.stack)-1].screen = next
	return m, cmd
}

func (m *appModel) handleNav(msg navMsg) (tea.Model, tea.Cmd) {
	switch msg.kind {
	case navAdvance:
		switch m.current().kind {
		case kindProject:
			m.push(newChoicesScreen(m.sess), kindChoices)
		case kindChoices:
			m.push(newRatingsScreen(m.sess), kindRatings)
		case kindRatings:
			m.push(newPreviewScreen(m.sess), kindPreview)
		}
	case navBack:
		m.pop()
	case navQuit:
		m.quit = true
		return m, tea.Quit
	}
	return m, nil
}

func (m *appModel) View() string {
	w := clampMin(m.width, minWidth)
	h := clampMin(m.height, minHeight)

	cur := m.current()
	if cur.screen == nil {
		return ""
	}

	header := headerStyle.Render(cur.screen.Title())
	footer := footerStyle.Render(cur.screen.Help())

	bodyHeight := h - 2 // one line each for header and footer
	if bodyHeight < 1 {
		bodyHeight = 1
	}
	body := cur.screen.View(w, bodyHeight)

	full := lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
	// Final safety net: no matter what an individual screen produced, never
	// hand the terminal a line wider than it is or more lines than fit.
	return lipgloss.NewStyle().MaxWidth(w).MaxHeight(h).Render(full)
}

// clampMin returns v, or min if v is smaller. Terminals report a 0x0 size
// before the first WindowSizeMsg arrives, and this keeps every downstream
// width/height calculation away from zero and negative values.
func clampMin(v, min int) int {
	if v < min {
		return min
	}
	return v
}

// clampInt constrains v to [lo, hi]. hi < lo is treated as "no room", and
// clamps to lo.
func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// sizedBox is the per-screen counterpart to appModel.View's final safety
// net: it guarantees a screen's own View never hands back a line longer than
// width or more lines than height, regardless of what was built above it.
func sizedBox(content string, width, height int) string {
	return lipgloss.NewStyle().MaxWidth(width).MaxHeight(height).Render(content)
}
