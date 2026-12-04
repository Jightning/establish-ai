package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	establish "github.com/jightning/establish-ai"
	"github.com/jightning/establish-ai/internal/apply"
	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/buildinfo"
	"github.com/jightning/establish-ai/internal/doctor"
	"github.com/jightning/establish-ai/internal/plan"
	"github.com/jightning/establish-ai/internal/planview"
	"github.com/jightning/establish-ai/internal/profile"
	"github.com/jightning/establish-ai/internal/registry"
	"github.com/jightning/establish-ai/internal/session"
	"github.com/jightning/establish-ai/internal/tui"
)

// run dispatches to a command flow and returns the process exit code.
func run(opts options) (int, error) {
	if opts.showVersion {
		fmt.Printf("%s %s\n", buildinfo.Name, buildinfo.Version)
		return exitOK, nil
	}

	reg, err := registry.Load(establish.Templates(), opts.templates)
	if err != nil {
		return exitBadRegistry, err
	}
	if opts.doctor {
		return runDoctor(reg, opts.target)
	}
	if opts.validate {
		return runValidate(reg)
	}

	sess, err := session.New(reg, opts.target)
	if err != nil {
		return exitUsage, err
	}
	sess.Force = opts.force

	if opts.profileName != "" || opts.replayPath != "" {
		return runHeadless(sess, opts)
	}
	return runInteractive(sess, opts)
}

// runValidate reports on the loaded registry. Load has already validated it, so
// reaching here means everything checked out.
func runValidate(reg *registry.Registry) (int, error) {
	fmt.Printf("Registry OK\n\n")
	fmt.Printf("Sources\n  %s\n\n", strings.Join(reg.Sources, "\n  "))

	fmt.Printf("Axes (%d)\n", len(reg.Axes))
	for _, a := range reg.Axes {
		fmt.Printf("  %-12s %-24s default %d\n", a.ID, a.Label, a.Default)
	}

	fmt.Printf("\nModules (%d)\n", len(reg.Modules))
	for _, m := range reg.Modules {
		fmt.Printf("  %-14s priority %-4d when %-24s %s\n", m.ID, m.Priority, m.Condition(), m.Origin)
	}
	return exitOK, nil
}

// runHeadless generates from saved ratings without opening the wizard.
func runHeadless(sess *session.Session, opts options) (int, error) {
	prof, err := loadProfile(opts)
	if err != nil {
		return exitUsage, err
	}
	sess.SetRatings(axis.Ratings(prof.Ratings))
	sess.SetChoices(prof.Choices)
	if prof.Choices["workflow"] == "superpowers" && sess.Choices["workflow"] == "standard" {
		fmt.Fprintln(os.Stderr, "note: Superpowers was retired. This run uses the design interview skill.")
	}
	if prof.Choices["autonomy"] == "autonomous" && sess.Choices["autonomy"] == "balanced" {
		fmt.Fprintln(os.Stderr, "note: Autonomous and Balanced were merged. This run asks for decisions when needed.")
	}
	if prof.ProjectName != "" && opts.replayPath != "" {
		// A replayed project keeps its own name only when the target is that
		// same project; otherwise the target directory names the new project.
		if sameDir(opts.replayPath, sess.Target) {
			sess.ProjectName = prof.ProjectName
		}
	}
	warnUnknownAxes(sess, prof)

	p, err := sess.Plan()
	if err != nil {
		return exitBadRegistry, err
	}
	if p.HasConflicts() {
		fmt.Print(planview.Report(p))
		return exitConflict, fmt.Errorf("plan has conflicts; nothing was written")
	}
	if opts.dryRun {
		fmt.Print(planview.Report(p))
		return exitOK, nil
	}

	result, err := sess.Apply(&p)
	if err != nil {
		printResult(sess, result)
		return exitWriteFailed, err
	}
	printResult(sess, result)
	return finish(sess, opts)
}

// runInteractive opens the wizard, then honours --dry-run by reporting instead
// of writing.
func runInteractive(sess *session.Session, opts options) (int, error) {
	if opts.dryRun {
		p, err := sess.Plan()
		if err != nil {
			return exitBadRegistry, err
		}
		fmt.Print(planview.Report(p))
		fmt.Printf("\n(--dry-run uses default ratings; pass --profile or --replay to preview saved ones)\n")
		if p.HasConflicts() {
			return exitConflict, nil
		}
		return exitOK, nil
	}

	result, ok, err := tui.Run(sess)
	if err != nil {
		return exitWriteFailed, err
	}
	if !ok {
		fmt.Println("Cancelled; nothing was written.")
		return exitCancelled, nil
	}
	printResult(sess, result)
	return finish(sess, opts)
}

// finish handles post-generation bookkeeping shared by both flows.
func finish(sess *session.Session, opts options) (int, error) {
	if opts.saveProfile == "" {
		return exitOK, nil
	}
	path, err := profile.NamedPath(opts.saveProfile)
	if err != nil {
		return exitUsage, err
	}
	if err := profile.Save(path, profile.New(sess.ProjectName, sess.Ratings, sess.Choices, nil)); err != nil {
		return exitWriteFailed, err
	}
	fmt.Printf("\nSaved profile %q; reuse it with --profile %s\n", opts.saveProfile, opts.saveProfile)
	return exitOK, nil
}

// loadProfile resolves --profile or --replay to a stored set of ratings.
func loadProfile(opts options) (profile.Profile, error) {
	if opts.profileName != "" {
		path, err := profile.NamedPath(opts.profileName)
		if err != nil {
			return profile.Profile{}, err
		}
		prof, err := profile.Load(path)
		if err != nil {
			if names := profile.List(); len(names) > 0 {
				return profile.Profile{}, fmt.Errorf("%w\nsaved profiles: %s", err, strings.Join(names, ", "))
			}
			return profile.Profile{}, err
		}
		return prof, nil
	}

	path := opts.replayPath
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, profile.FileName)
	}
	return profile.Load(path)
}

// warnUnknownAxes tells the user when a saved profile mentions axes this
// registry no longer has, rather than silently dropping them.
func warnUnknownAxes(sess *session.Session, prof profile.Profile) {
	extra := axis.Unknown(sess.Registry.Axes, prof.Ratings)
	if len(extra) > 0 {
		fmt.Fprintf(os.Stderr, "note: ignoring unknown axes in profile: %s\n", strings.Join(extra, ", "))
	}
}

// printResult summarises a completed run.
func printResult(sess *session.Session, result apply.Result) {
	fmt.Printf("\nWrote %d file(s) to %s\n", len(result.Written), sess.Target)
	for _, path := range result.Written {
		fmt.Printf("  %s %s\n", planview.Marker(plan.StatusCreate), path)
	}
	if len(result.Skipped) > 0 {
		fmt.Printf("\nSkipped %d existing file(s); pass --force to overwrite:\n", len(result.Skipped))
		for _, path := range result.Skipped {
			fmt.Printf("  %s %s\n", planview.Marker(plan.StatusSkipExisting), path)
		}
	}
	fmt.Printf("\nOpen %s in your assistant to start. WORKFLOW.md has the setup details.\n", sess.Target)
}

// sameDir reports whether two paths refer to the same directory.
func sameDir(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	return errA == nil && errB == nil && absA == absB
}

// runDoctor compares the target project with this machine's settings.
//
// It only reads and reports. Editing someone's machine-wide settings without
// asking would be a surprising thing for a scaffolding tool to do.
func runDoctor(reg *registry.Registry, target string) (int, error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return exitUsage, err
	}

	report, err := doctor.Inspect(reg.Skills, reg.Root, abs)
	if err != nil {
		return exitUsage, err
	}
	fmt.Print(doctor.Render(report))
	return exitOK, nil
}
