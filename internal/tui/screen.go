package tui

import tea "github.com/charmbracelet/bubbletea"

// Screen is one page of the wizard. It is a small interface so adding a new
// page is additive: a new screen_*.go file plus one line wiring it into the
// app's navigation.
type Screen interface {
	// Update handles one message and returns the screen that should be
	// current afterwards (usually itself) along with any command to run.
	Update(msg tea.Msg) (Screen, tea.Cmd)
	// View renders the screen's body into the given content area. Screens
	// must never emit a line longer than width or more than height lines.
	View(width, height int) string
	// Title names the screen for the header.
	Title() string
	// Help describes the screen's key bindings for the footer.
	Help() string
}
