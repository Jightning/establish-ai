// Package policy holds executable constraints on the binary as a whole.
//
// It contains no production code: the constraints are the tests.
package policy

import (
	"os/exec"
	"strings"
	"testing"
)

const (
	mainPackage  = "../../cmd/establish-ai"
	modulePrefix = "github.com/jightning/establish-ai/"
)

// neverLinked must not appear anywhere in the binary, including dependencies.
//
// These are the packages that can actually reach the network. The offline
// promise in docs/idea.md is a property of the build, not a convention, and
// this check admits no exemptions: if a dependency ever pulls one of these in,
// the correct response is to replace the dependency, not to relax the test.
var neverLinked = map[string]string{
	"net":      "the binary must never open a socket",
	"net/http": "the binary must never make a network request",
}

// neverImportedByUs must not be imported by this project's own packages.
//
// Transitive dependencies may legitimately link these — see linkedExemptions —
// but nothing we write may call them. This is the part of the guarantee that is
// fully within our control, so it is enforced strictly.
var neverImportedByUs = map[string]string{
	"net":      "no sockets",
	"net/http": "no network requests",
	"net/url":  "no URLs are fetched or constructed by this program",
	"os/exec":  "the tool writes files and never executes commands",
}

// linkedExemptions records packages that are linked into the binary by a
// dependency, along with why that is acceptable.
//
// Each entry names the exact importer. A new importer of the same package is a
// new decision and fails this test until it is reviewed and recorded here.
var linkedExemptions = map[string]struct {
	importer string
	reason   string
}{
	"os/exec": {
		importer: "github.com/charmbracelet/bubbletea",
		reason: "bubbletea offers tea.ExecProcess for suspending the UI to run an editor. " +
			"This program never calls it, and TestOurCodeNeverImportsExecOrNet proves no " +
			"establish-ai package can.",
	},
	"net/url": {
		importer: "text/template",
		reason: "text/template links net/url for its urlquery escaping function. It performs " +
			"string manipulation only and opens no connections.",
	},
}

// TestNoNetworkingIsLinked is the hard guarantee: nothing in the binary can
// reach the network.
func TestNoNetworkingIsLinked(t *testing.T) {
	for pkg := range importGraph(t) {
		if reason, forbidden := neverLinked[pkg]; forbidden {
			t.Errorf("the binary links %q, but %s", pkg, reason)
		}
	}
}

// TestOurCodeNeverImportsExecOrNet constrains the code this project owns.
func TestOurCodeNeverImportsExecOrNet(t *testing.T) {
	for pkg, imported := range importGraph(t) {
		if !strings.HasPrefix(pkg, modulePrefix) {
			continue
		}
		for _, dep := range imported {
			if reason, forbidden := neverImportedByUs[dep]; forbidden {
				t.Errorf("%s imports %q, but %s", pkg, dep, reason)
			}
		}
	}
}

// TestLinkedExemptionsStillApply fails when an exempted package is pulled in by
// someone other than the recorded importer, so an exemption cannot silently
// widen over time.
func TestLinkedExemptionsStillApply(t *testing.T) {
	graph := importGraph(t)

	for target, exemption := range linkedExemptions {
		for pkg, imported := range graph {
			if pkg == target || pkg == exemption.importer {
				continue
			}
			for _, dep := range imported {
				if dep == target {
					t.Errorf("%q is imported by %s, which is not the recorded exemption (%s: %s)",
						target, pkg, exemption.importer, exemption.reason)
				}
			}
		}
	}
}

// importGraph returns every package linked into the binary, mapped to its
// direct imports, in a single `go list` invocation.
func importGraph(t *testing.T) map[string][]string {
	t.Helper()

	const format = `{{.ImportPath}}{{range .Imports}} {{.}}{{end}}`
	out, err := exec.Command("go", "list", "-deps", "-f", format, mainPackage).Output()
	if err != nil {
		t.Skipf("cannot run `go list` in this environment: %v", err)
	}

	graph := make(map[string][]string)
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		graph[fields[0]] = fields[1:]
	}
	return graph
}
