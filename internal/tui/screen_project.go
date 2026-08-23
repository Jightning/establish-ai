package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jightning/establish-ai/internal/session"
)

// projectScreen is the wizard's first page: an editable project name and a
// read-only look at the target directory it will scaffold into.
type projectScreen struct {
	sess *session.Session

	name   []rune
	cursor int
}

func newProjectScreen(sess *session.Session) *projectScreen {
	name := []rune(sess.ProjectName)
	return &projectScreen{
		sess:   sess,
		name:   name,
		cursor: len(name),
	}
}

func (s *projectScreen) Title() string { return "Project" }

func (s *projectScreen) Help() string {
	return "type to rename · enter continue · ctrl+c quit"
}

func (s *projectScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}

	switch key.Type {
	case tea.KeyEnter:
		if strings.TrimSpace(string(s.name)) == "" {
			return s, nil // an empty project name would produce an empty directory base
		}
		s.commit()
		return s, navCmd(navAdvance)

	case tea.KeyBackspace:
		if s.cursor > 0 && s.cursor <= len(s.name) {
			s.name = append(s.name[:s.cursor-1], s.name[s.cursor:]...)
			s.cursor--
		}

	case tea.KeyDelete:
		if s.cursor >= 0 && s.cursor < len(s.name) {
			s.name = append(s.name[:s.cursor], s.name[s.cursor+1:]...)
		}

	case tea.KeyLeft:
		if s.cursor > 0 {
			s.cursor--
		}

	case tea.KeyRight:
		if s.cursor < len(s.name) {
			s.cursor++
		}

	case tea.KeyHome:
		s.cursor = 0

	case tea.KeyEnd:
		s.cursor = len(s.name)

	case tea.KeySpace:
		s.insert(' ')

	case tea.KeyRunes:
		for _, r := range key.Runes {
			s.insert(r)
		}
	}

	s.clampCursor()
	s.commit()
	return s, nil
}

func (s *projectScreen) insert(r rune) {
	s.clampCursor()
	s.name = append(s.name[:s.cursor], append([]rune{r}, s.name[s.cursor:]...)...)
	s.cursor++
}

func (s *projectScreen) clampCursor() {
	s.cursor = clampInt(s.cursor, 0, len(s.name))
}

// commit mirrors the edit buffer into the session so the live preview on
// later screens reflects the latest name immediately.
func (s *projectScreen) commit() {
	s.sess.ProjectName = string(s.name)
}

func (s *projectScreen) View(width, height int) string {
	width = clampMin(width, minWidth)
	_ = clampMin(height, minHeight)

	name := string(s.name)
	s.clampCursor()

	var field string
	if s.cursor >= len(s.name) {
		field = name + cursorStyle.Render(" ")
	} else {
		before := string(s.name[:s.cursor])
		at := cursorStyle.Render(string(s.name[s.cursor]))
		after := string(s.name[s.cursor+1:])
		field = before + at + after
	}

	lines := []string{
		labelStyle.Render("Project name"),
		"  " + field,
		"",
		labelStyle.Render("Target directory"),
		"  " + subtleStyle.Render(s.sess.Target),
	}

	out := strings.Join(lines, "\n")
	return sizedBox(out, width, height)
}
