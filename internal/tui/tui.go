// Package tui implements the interactive wizard: a Bubble Tea program that
// walks the user from a project name through axis ratings to a previewed and
// finally applied plan.
//
// Screens are pure Elm-style models (see Screen in screen.go); the only
// impure edges are Run, which owns the terminal program, and session.Session,
// which the screens read and mutate directly as the user answers questions.
package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jightning/establish-ai/internal/apply"
	"github.com/jightning/establish-ai/internal/session"
)

// Run drives the interactive wizard to completion.
//
// It returns the apply result when the user completed a run (ok is true), or
// ok=false if they quit at any point before generating. err is non-nil only
// for a failure of the terminal program itself, not for anything the wizard
// can recover from and show inline.
func Run(s *session.Session) (result apply.Result, ok bool, err error) {
	m := newAppModel(s)
	p := tea.NewProgram(m, tea.WithAltScreen())

	finalModel, err := p.Run()
	if err != nil {
		return apply.Result{}, false, err
	}

	final, valid := finalModel.(*appModel)
	if !valid {
		return apply.Result{}, false, nil
	}
	return final.result, final.applied, nil
}
