// Command establish-ai scaffolds a new project's AI working environment from
// local templates.
//
// This file parses flags and maps errors to exit codes. All behaviour lives in
// internal packages.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/jightning/establish-ai/internal/buildinfo"
	"github.com/jightning/establish-ai/internal/profile"
	"github.com/jightning/establish-ai/internal/registry"
)

// Exit codes, documented in docs/architecture.md section 7.
const (
	exitOK          = 0
	exitUsage       = 1
	exitBadRegistry = 2
	exitConflict    = 3
	exitWriteFailed = 4
	exitCancelled   = 130
)

// options is the parsed command line.
type options struct {
	target      string
	profileName string
	replayPath  string
	saveProfile string
	templates   string
	dryRun      bool
	force       bool
	validate    bool
	doctor      bool
	showVersion bool
}

func main() {
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n\n", buildinfo.Name, err)
		usage(os.Stderr)
		os.Exit(exitUsage)
	}

	code, err := run(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", buildinfo.Name, err)
	}
	os.Exit(code)
}

func parseArgs(args []string) (options, error) {
	var opts options

	fs := flag.NewFlagSet(buildinfo.Name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { usage(os.Stderr) }

	fs.StringVar(&opts.profileName, "profile", "", "generate non-interactively from a saved profile name")
	fs.StringVar(&opts.replayPath, "replay", "", "generate non-interactively from an existing project's "+profile.FileName)
	fs.StringVar(&opts.saveProfile, "save-profile", "", "save this run's ratings under the given name")
	fs.StringVar(&opts.templates, "templates", "", "override the user template directory")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "print the plan without writing anything")
	fs.BoolVar(&opts.force, "force", false, "overwrite existing files instead of skipping them")
	fs.BoolVar(&opts.validate, "validate", false, "validate the template registry and exit")
	fs.BoolVar(&opts.doctor, "doctor", false, "compare this project with your machine-wide assistant settings")
	fs.BoolVar(&opts.showVersion, "version", false, "print the version and exit")

	if err := fs.Parse(args); err != nil {
		return opts, errors.New("invalid arguments")
	}

	rest := fs.Args()
	if len(rest) > 1 {
		return opts, fmt.Errorf("expected at most one target directory, got %d", len(rest))
	}
	if len(rest) == 1 {
		opts.target = rest[0]
	} else {
		opts.target = "."
	}

	if opts.profileName != "" && opts.replayPath != "" {
		return opts, errors.New("--profile and --replay are mutually exclusive")
	}
	if opts.templates == "" {
		opts.templates = registry.DefaultOverlayDir()
	}
	return opts, nil
}

func usage(w *os.File) {
	fmt.Fprintf(w, `%[1]s — scaffold a project's AI working environment from local templates.

Usage:
  %[1]s [flags] [directory]

The directory defaults to the current one. With no flags, %[1]s opens an
interactive wizard: rate the project across a few axes, review the plan, and
generate. Existing files are skipped unless --force is given.

Flags:
  --profile <name>    generate non-interactively from a saved profile
  --replay <path>     generate non-interactively from a project's %[2]s
  --save-profile <n>  save this run's ratings under the given name
  --templates <dir>   override the user template directory
  --dry-run           print the plan without writing anything
  --force             overwrite existing files instead of skipping them
  --validate          validate the template registry and exit
  --doctor            report plugins enabled machine-wide that this project
                      also supplies, and what the overlap costs
  --version           print the version and exit

Examples:
  %[1]s ~/projects/blog        scaffold interactively
  %[1]s --profile blog .       reuse saved ratings
  %[1]s --dry-run --replay .   show what a re-run would change
`, buildinfo.Name, profile.FileName)

	if names := profile.List(); len(names) > 0 {
		fmt.Fprintf(w, "\nSaved profiles: %s\n", strings.Join(names, ", "))
	}
}
