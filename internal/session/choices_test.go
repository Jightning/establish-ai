package session_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/choice"
	"github.com/jightning/establish-ai/internal/session"
)

// scaffold runs a full plan and apply, returning the target directory.
func scaffold(t *testing.T, ratings axis.Ratings, choices choice.Selections) string {
	t.Helper()

	target := t.TempDir()
	s := newSession(t, target)
	if ratings != nil {
		s.SetRatings(ratings)
	}
	s.SetChoices(choices)

	p, err := s.Plan()
	if err != nil {
		t.Fatalf("building plan: %v", err)
	}
	if _, err := s.Apply(&p); err != nil {
		t.Fatalf("applying plan: %v", err)
	}
	return target
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return string(data)
}

// instructions reads the assembled instruction document from wherever the
// selected assistants left it. With no assistant it stays at AGENTS.md; with
// one, it is mirrored there and the original is dropped.
func instructions(t *testing.T, dir string) string {
	t.Helper()
	for _, p := range []string{".claude/CLAUDE.md", "AGENTS.md"} {
		if exists(dir, p) {
			return read(t, dir, p)
		}
	}
	t.Fatalf("no instruction document written in %s", dir)
	return ""
}

func exists(dir, name string) bool {
	_, err := os.Stat(filepath.Join(dir, name))
	return err == nil
}

// Knowing what you are building does not mean you have decided how, so the two
// documents are tracked separately.
func TestIdeaAndArchitectureAreIndependent(t *testing.T) {
	fresh := scaffold(t, nil, choice.Selections{})
	if !exists(fresh, "docs/idea.md") || !exists(fresh, "docs/architecture.md") {
		t.Error("a fresh project should get both stubs")
	}

	// The case this split exists for: the idea is written, the design is not.
	mixed := scaffold(t, nil, choice.Selections{"idea_exists": true})
	if exists(mixed, "docs/idea.md") {
		t.Error("an idea stub should not overwrite an idea that is already written")
	}
	if !exists(mixed, "docs/architecture.md") {
		t.Error("the architecture stub is still needed when only the idea exists")
	}

	prompts := read(t, mixed, "PROMPTS.md")
	if strings.Contains(prompts, "Write the idea down") {
		t.Error("should not ask for an idea that is already written")
	}
	if !strings.Contains(prompts, "Design the architecture") {
		t.Error("should still ask for the architecture")
	}
}

// The instruction file has to say which documents are real and which are stubs,
// or it points the assistant at an empty file as though it were authoritative.
func TestDocsSectionReflectsWhatExists(t *testing.T) {
	mixed := instructions(t, scaffold(t, nil, choice.Selections{"idea_exists": true}))

	if !strings.Contains(mixed, "`docs/idea.md` is written") {
		t.Error("a written idea should be described as written")
	}
	if !strings.Contains(mixed, "`docs/architecture.md` is still a stub") {
		t.Error("an unwritten architecture should be described as a stub")
	}
}

func TestMultiChoiceSelectsOneModulePerValue(t *testing.T) {
	target := t.TempDir()
	s := newSession(t, target)
	s.SetChoices(choice.Selections{"languages": []string{"go", "rust"}})

	p, err := s.Plan()
	if err != nil {
		t.Fatalf("building plan: %v", err)
	}

	mods := strings.Join(p.Modules, " ")
	for _, want := range []string{"lang-go", "lang-rust"} {
		if !strings.Contains(mods, want) {
			t.Errorf("modules %q missing %q", mods, want)
		}
	}
	if strings.Contains(mods, "lang-python") {
		t.Error("an unselected language should not be included")
	}
}

// The point of the rewrite: CLAUDE.md must not grow with the number of matched
// modules. This is the regression test for that guarantee.
func TestContextFileStaysSmallAsSelectionGrows(t *testing.T) {
	lean := scaffold(t, axis.Ratings{}, choice.Selections{"workflow": "minimal"})

	loaded := scaffold(t,
		axis.Ratings{"frontend": 10, "backend": 10, "auth": 10, "data": 10, "infra": 10, "tooling": 10},
		choice.Selections{
			"workflow":    "superpowers",
			"docs_lookup": true,
			"e2e_tests":   true,
			"languages":   []string{"go", "typescript", "rust"},
			"hosting":     []string{"vercel", "aws"},
		})

	leanLines := strings.Count(instructions(t, lean), "\n")
	loadedLines := strings.Count(instructions(t, loaded), "\n")

	if loadedLines > 50 {
		t.Errorf("CLAUDE.md is %d lines, over the 50 line budget", loadedLines)
	}
	if loadedLines-leanLines > 8 {
		t.Errorf("CLAUDE.md grew %d lines between the leanest and heaviest selection; it should be near constant",
			loadedLines-leanLines)
	}
}

// Skills that ship files are copied; everything else is declared. There is no
// setting, because 23 of the plugins the templates can enable are servers,
// agents, or hooks with no file to copy at all.
func TestSkillBearingPluginsAreCopied(t *testing.T) {
	dir := scaffold(t, axis.Ratings{}, choice.Selections{"workflow": "superpowers"})

	if !exists(dir, ".claude/skills/brainstorming/SKILL.md") {
		t.Error("a plugin that ships skills should land as files in the project")
	}
	if strings.Contains(read(t, dir, ".claude/settings.json"), "superpowers@") {
		t.Error("a copied plugin should not also be declared")
	}
}

// A plugin with no SKILL.md payload can only ever be declared. This is the
// invariant that made the generated manifest necessary, and the reason a
// vendored-only mode was never actually available to offer.
func TestServerBackedPluginIsAlwaysDeclared(t *testing.T) {
	dir := scaffold(t, axis.Ratings{}, choice.Selections{"docs_lookup": true})
	if !strings.Contains(read(t, dir, ".claude/settings.json"), "context7@") {
		t.Error("context7 has no files to copy and must be declared")
	}
}

// The split is not a preference. Most enabled plugins physically cannot be
// copied, so any setting offering "all local" would have been a lie.
func TestMostPluginsCannotBeVendoredAtAll(t *testing.T) {
	reg := newSession(t, t.TempDir()).Registry

	var copyable, fetchOnly int
	for _, info := range reg.Skills.Plugins {
		if info.Vendorable() {
			copyable++
			continue
		}
		fetchOnly++
	}
	if fetchOnly == 0 {
		t.Fatal("if every plugin could be copied, offering a local-only mode would be honest")
	}
	t.Logf("%d plugins copied, %d can only be fetched", copyable, fetchOnly)
}

var _ = session.Session{}

// Detection seeds docs_exist so the user is not asked about something the
// directory can already answer.
func TestIdeaExistsIsDetectedFromTheTarget(t *testing.T) {
	target := t.TempDir()
	if err := os.MkdirAll(filepath.Join(target, "docs"), 0o755); err != nil {
		t.Fatalf("preparing target: %v", err)
	}
	if err := os.WriteFile(filepath.Join(target, "docs", "idea.md"), []byte("# Idea\n\nA real one.\n"), 0o644); err != nil {
		t.Fatalf("writing idea: %v", err)
	}

	s := newSession(t, target)
	if on, _ := s.Choices["idea_exists"].(bool); !on {
		t.Error("an existing idea doc should switch docs_exist on by itself")
	}

	// An empty file is a stub, not a written idea.
	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, "docs"), 0o755); err != nil {
		t.Fatalf("preparing target: %v", err)
	}
	if err := os.WriteFile(filepath.Join(empty, "docs", "idea.md"), nil, 0o644); err != nil {
		t.Fatalf("writing empty idea: %v", err)
	}
	if on, _ := newSession(t, empty).Choices["idea_exists"].(bool); on {
		t.Error("an empty stub should not count as an idea that is already written")
	}
}

// Autonomy and testing are separate settings. How far the assistant goes
// between check-ins is a different question from whether it runs verification
// itself, and a project can want any combination.
func TestAutonomyAndTestingAreIndependent(t *testing.T) {
	cautious := instructions(t, scaffold(t, axis.Ratings{}, choice.Selections{
		"autonomy": "guided", "testing": "manual"}))
	if !strings.Contains(cautious, "Propose before acting") {
		t.Error("guided autonomy did not replace the Autonomy section")
	}
	if !strings.Contains(cautious, "Don't run tests") {
		t.Error("manual testing did not replace the Testing section")
	}

	// The combination the split exists for: decides freely, but runs nothing.
	mixed := instructions(t, scaffold(t, axis.Ratings{}, choice.Selections{
		"autonomy": "autonomous", "testing": "manual"}))
	if !strings.Contains(mixed, "without checking in") {
		t.Error("autonomous autonomy did not apply")
	}
	if !strings.Contains(mixed, "Don't run tests") {
		t.Error("manual testing should still apply when autonomy is high")
	}
}

// Manual testing must not read as "verify less". It hands the run back to the
// user, and still has to say what a correct result looks like.
func TestManualTestingStillDemandsVerification(t *testing.T) {
	out := instructions(t, scaffold(t, axis.Ratings{}, choice.Selections{"testing": "manual"}))
	if !strings.Contains(out, "what a correct") {
		t.Errorf("manual testing should still specify the expected result:\n%s", out)
	}
}

// A plugin from a second marketplace needs that marketplace declared with it,
// and a project should carry only the marketplaces it actually draws from.
func TestSecondMarketplaceIsDeclaredOnlyWhenUsed(t *testing.T) {
	plain := read(t, scaffold(t, axis.Ratings{"tooling": 5}, choice.Selections{}), ".claude/settings.json")
	if strings.Contains(plain, "ui-ux-pro-max-skill") {
		t.Error("a project that enables nothing from the second marketplace should not declare it")
	}

	art := read(t, scaffold(t, axis.Ratings{"frontend": 9}, choice.Selections{}), ".claude/settings.json")
	if !strings.Contains(art, "ui-ux-pro-max@ui-ux-pro-max-skill") {
		t.Error("frontend 9 should enable the deep design library")
	}
	if !strings.Contains(art, "nextlevelbuilder/ui-ux-pro-max-skill") {
		t.Error("the plugin's marketplace must be declared alongside it, or Claude Code cannot find it")
	}
}

// frontend now has three levels, which is what the derived-level machinery was
// built for: adding a condition changed the wizard with no axes.yaml edit.
func TestFrontendHasThreeLevels(t *testing.T) {
	s := newSession(t, t.TempDir())
	if got := s.Levels("frontend"); len(got) != 3 {
		t.Errorf("frontend levels = %v, want three", got)
	}
}

// Ratings are stored as plain numbers, but only a few of those numbers mean
// anything. A profile carrying an off-level value would behave as the level
// below it while displaying and re-saving as itself.
func TestRatingsSnapToRealLevels(t *testing.T) {
	s := newSession(t, t.TempDir())
	levels := s.Levels("frontend")

	s.SetRatings(axis.Ratings{"frontend": 7})
	if got := s.Ratings["frontend"]; got != 6 {
		t.Errorf("frontend 7 stored as %d, want it snapped to 6 (levels %v)", got, levels)
	}

	s.SetRatings(axis.Ratings{"frontend": 10})
	if got := s.Ratings["frontend"]; got != 9 {
		t.Errorf("frontend 10 stored as %d, want it snapped to 9", got)
	}

	s.SetRatings(axis.Ratings{"frontend": 2})
	if got := s.Ratings["frontend"]; got != 0 {
		t.Errorf("frontend 2 stored as %d, want it snapped to 0", got)
	}
}

// Every vendored plugin must actually land as skill files in the project. The
// ui-ux-pro-max bug was exactly this: the plugin resolved, but its skills were
// in a layout nothing looked at, so it silently contributed nothing.
func TestEveryVendoredPluginProducesSkillFiles(t *testing.T) {
	reg := newSession(t, t.TempDir()).Registry

	for name, info := range reg.Skills.Plugins {
		if !info.Vendorable() {
			continue
		}
		found := 0
		err := fs.WalkDir(reg.Root, info.Path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && d.Name() == "SKILL.md" {
				found++
			}
			return nil
		})
		if err != nil {
			t.Errorf("vendored plugin %q: walking %q: %v", name, info.Path, err)
			continue
		}
		if found == 0 {
			t.Errorf("vendored plugin %q has a path but no SKILL.md under it", name)
		}
	}
}

// Every plugin a template enables must be in the manifest, or the plan fails at
// build time with an error the user cannot act on.
func TestEveryEnabledPluginIsInTheManifest(t *testing.T) {
	reg := newSession(t, t.TempDir()).Registry

	for _, m := range reg.Modules {
		for _, name := range m.Enables {
			info, ok := reg.Skills.Plugin(name)
			if !ok {
				t.Errorf("module %s enables %q, which is not in the manifest", m.ID, name)
				continue
			}
			if _, ok := reg.Skills.Marketplaces[info.Marketplace]; !ok {
				t.Errorf("plugin %q names marketplace %q, which is not declared", name, info.Marketplace)
			}
		}
	}
}

// The instruction document is written once and mirrored, so every assistant
// gets the same bytes and the copies cannot drift.
func TestMirroredInstructionsAreIdentical(t *testing.T) {
	dir := scaffold(t, axis.Ratings{}, choice.Selections{
		"assistants": []string{"agents-md", "claude", "cursor", "gemini"}})

	canonical := read(t, dir, "AGENTS.md")
	for _, mirror := range []string{".claude/CLAUDE.md", ".cursor/rules/project.mdc", "GEMINI.md"} {
		if got := read(t, dir, mirror); got != canonical {
			t.Errorf("%s differs from AGENTS.md", mirror)
		}
	}
}

// Plugins are a Claude Code mechanism. Choosing another assistant should not
// leave a .claude directory behind.
func TestNonClaudeAssistantGetsNoClaudeFiles(t *testing.T) {
	dir := scaffold(t, axis.Ratings{"tooling": 5, "frontend": 6}, choice.Selections{
		"assistants": []string{"cursor"}})

	if exists(dir, ".claude/settings.json") {
		t.Error("a Cursor-only project should not get Claude settings")
	}
	if exists(dir, ".claude/CLAUDE.md") {
		t.Error("a Cursor-only project should not get a Claude instruction file")
	}
	if !exists(dir, ".cursor/rules/project.mdc") {
		t.Error("Cursor should get its own instruction file")
	}
	if exists(dir, "AGENTS.md") {
		t.Error("AGENTS.md should be dropped once an assistant has its own copy")
	}
}

// Selecting several assistants writes one file each, from the same source.
func TestEveryAssistantValueProducesItsFile(t *testing.T) {
	paths := map[string]string{
		"claude":   ".claude/CLAUDE.md",
		"cursor":   ".cursor/rules/project.mdc",
		"copilot":  ".github/copilot-instructions.md",
		"gemini":   "GEMINI.md",
		"windsurf": ".windsurf/rules/project.md",
	}
	for value, path := range paths {
		dir := scaffold(t, axis.Ratings{}, choice.Selections{"assistants": []string{value}})
		if !exists(dir, path) {
			t.Errorf("assistant %q did not produce %s", value, path)
		}
	}
}

// AGENTS.md is the sensible default when no assistant is named, and is dropped
// once every copy has a home. Writing both leaves two files saying the same
// thing.
func TestCanonicalIsKeptOnlyWhenWanted(t *testing.T) {
	none := scaffold(t, axis.Ratings{}, choice.Selections{"assistants": []string{}})
	if !exists(none, "AGENTS.md") {
		t.Error("with no assistant selected the document should stay at AGENTS.md")
	}

	claude := scaffold(t, axis.Ratings{}, choice.Selections{"assistants": []string{"claude"}})
	if exists(claude, "AGENTS.md") {
		t.Error("Claude alone should not also leave an AGENTS.md behind")
	}
	if !exists(claude, ".claude/CLAUDE.md") {
		t.Error("Claude should get its own copy")
	}

	both := scaffold(t, axis.Ratings{}, choice.Selections{
		"assistants": []string{"claude", "agents-md"}})
	if !exists(both, "AGENTS.md") || !exists(both, ".claude/CLAUDE.md") {
		t.Error("asking for both should produce both")
	}
}
