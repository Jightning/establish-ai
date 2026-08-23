package tui

import "github.com/jightning/establish-ai/internal/session"

// A Shot is one screen rendered to text.
type Shot struct {
	Title string
	Body  string
}

// Screenshots renders the wizard's screens without a terminal.
//
// Bubble Tea models are pure, so a screen can be built and asked to draw
// itself. This is how the layout is checked: the wizard is otherwise only
// verifiable by using it.
func Screenshots(s *session.Session, width, height int) []Shot {
	ratings := newRatingsScreen(s)
	shots := []Shot{{Title: ratings.Title(), Body: ratings.View(width, height)}}

	choices := newChoicesScreen(s)
	for range choices.pages() {
		shots = append(shots, Shot{Title: choices.Title(), Body: choices.View(width, height)})
		choices.turnPage(1)
	}
	return shots
}
