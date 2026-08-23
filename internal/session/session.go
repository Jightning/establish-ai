// Package session holds the state of one scaffolding run and turns it into a
// plan.
//
// Both the interactive wizard and the non-interactive flags drive a Session, so
// the preview a user sees and the files that get written are produced by the
// same calls in the same order.
package session

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/jightning/establish-ai/internal/apply"
	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/buildinfo"
	"github.com/jightning/establish-ai/internal/choice"
	"github.com/jightning/establish-ai/internal/plan"
	"github.com/jightning/establish-ai/internal/profile"
	"github.com/jightning/establish-ai/internal/registry"
	"github.com/jightning/establish-ai/internal/render"
	"github.com/jightning/establish-ai/internal/selection"
)

// A Session is the mutable state of one run.
type Session struct {
	Registry *registry.Registry

	// Target is the absolute directory to scaffold into.
	Target string
	// ProjectName seeds templates; it defaults to the target's base name.
	ProjectName string
	// Ratings are the user's axis values, always normalised to the registry.
	Ratings axis.Ratings
	// Choices are the user's non-numeric answers, normalised the same way.
	Choices choice.Selections
	// Force turns existing-file skips into overwrites.
	Force bool
}

// New starts a session with default ratings for the given target directory.
func New(reg *registry.Registry, target string) (*Session, error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return nil, fmt.Errorf("resolving target directory %q: %w", target, err)
	}
	choices := choice.Defaults(reg.Choices)
	detect(reg.Choices, abs, choices)

	s := &Session{
		Registry:    reg,
		Target:      abs,
		ProjectName: filepath.Base(abs),
		Ratings:     axis.Defaults(reg.Axes),
		Choices:     choices,
	}
	s.snap()
	return s, nil
}

// SetRatings replaces the ratings, normalising them against the registry's axes.
func (s *Session) SetRatings(r axis.Ratings) {
	s.Ratings = axis.Normalize(s.Registry.Axes, r)
	s.snap()
}

// SetChoices replaces the choices, normalising them against the registry.
func (s *Session) SetChoices(c choice.Selections) {
	s.Choices = choice.Normalize(s.Registry.Choices, c)
}

// Choose sets one choice. The value must already match the choice's type;
// normalisation discards anything the choice does not declare.
func (s *Session) Choose(choiceID string, value any) {
	next := choice.Selections{}
	for k, v := range s.Choices {
		next[k] = v
	}
	next[choiceID] = value
	s.Choices = choice.Normalize(s.Registry.Choices, next)
}

// plugins describes how enabled plugins reach the project for this run.
//
// There is nothing to choose here. A plugin that ships skill files is copied
// and one that does not is declared, because 23 of the plugins the templates
// can enable are servers, agents, or hooks with no file to copy at all.
func (s *Session) plugins() plan.Plugins {
	return plan.Plugins{
		Manifest: s.Registry.Skills,
		Root:     s.Registry.Root,
	}
}

// env is the environment module conditions are evaluated against.
func (s *Session) env() env {
	return env{ratings: s.Ratings, selection: s.Choices}
}

// Set adjusts one axis, clamping to the valid range.
func (s *Session) Set(axisID string, value int) {
	s.Ratings[axisID] = axis.Clamp(value)
	s.snap()
}

// Plan resolves the current ratings into a validated plan.
//
// It is safe to call on every keypress: building is pure and validation only
// stats the target paths.
func (s *Session) Plan() (plan.Plan, error) {
	mods, err := selection.Resolve(s.Registry.Modules, s.env())
	if err != nil {
		return plan.Plan{}, err
	}

	ids := make([]string, 0, len(mods))
	for _, m := range mods {
		ids = append(ids, m.ID)
	}
	ctx := render.NewContext(s.ProjectName, s.Target, buildinfo.Version, s.Ratings, ids)

	p, err := plan.Build(s.Target, mods, ctx, s.plugins())
	if err != nil {
		return plan.Plan{}, err
	}
	if err := plan.Validate(&p, s.Force); err != nil {
		return plan.Plan{}, err
	}
	return p, nil
}

// Apply writes the plan and records the run's inputs in the project.
func (s *Session) Apply(p *plan.Plan) (apply.Result, error) {
	result, err := apply.Execute(p)
	if err != nil {
		return result, err
	}

	wrote, err := s.writeProfile(p)
	if err != nil {
		return result, err
	}
	if wrote {
		result.Written = append(result.Written, profile.FileName)
	} else {
		result.Skipped = append(result.Skipped, profile.FileName)
	}
	return result, nil
}

// writeProfile records the ratings so the next similar project is one command,
// reporting whether it actually wrote.
//
// It is written after the files rather than as part of the plan, so its
// presence is proof that a run completed. An existing record of an earlier run
// is left alone, which keeps a re-run a genuine no-op.
func (s *Session) writeProfile(p *plan.Plan) (bool, error) {
	path := filepath.Join(s.Target, profile.FileName)
	if _, err := os.Stat(path); err == nil && !s.Force {
		return false, nil
	}
	if err := profile.Save(path, profile.New(s.ProjectName, s.Ratings, s.Choices, p.Modules)); err != nil {
		return false, err
	}
	return true, nil
}

// Levels returns the values of an axis that templates can actually distinguish.
//
// The wizard offers these rather than the raw 0..10 range, so it never asks the
// user to choose between two positions that select the same modules.
func (s *Session) Levels(axisID string) []int {
	return registry.Levels(s.Registry, axisID)
}

// StepAxis moves an axis to the next or previous distinguishable level.
func (s *Session) StepAxis(axisID string, delta int) {
	levels := s.Levels(axisID)
	if len(levels) == 0 {
		return
	}

	current := 0
	for i, v := range levels {
		if s.Ratings[axisID] >= v {
			current = i
		}
	}
	s.Set(axisID, levels[clamp(current+delta, 0, len(levels)-1)])
}

func clamp(v, lo, hi int) int {
	switch {
	case v < lo:
		return lo
	case v > hi:
		return hi
	default:
		return v
	}
}

// snap moves every rating onto a level the templates can actually distinguish.
//
// Ratings are still plain 0..10 numbers, because that is the domain the
// condition language compares against. But only a few of those values mean
// anything, so a profile carrying frontend: 7 when the levels are 0, 6 and 9
// would behave as 6 while displaying and re-saving as 7. Snapping keeps the
// stored value and the selected level the same thing.
func (s *Session) snap() {
	for _, a := range s.Registry.Axes {
		levels := registry.Levels(s.Registry, a.ID)
		if len(levels) == 0 {
			continue
		}
		chosen := levels[0]
		for _, v := range levels {
			if s.Ratings[a.ID] >= v {
				chosen = v
			}
		}
		s.Ratings[a.ID] = chosen
	}
}
