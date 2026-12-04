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

// instructions reads the policy shared by Codex and Claude Code.
func instructions(t *testing.T, dir string) string {
	t.Helper()
	return read(t, dir, "AGENTS.md")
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

}

// The architecture route works before and after the starter is filled in.
// The product intent pointer is still conditional on a written idea.
func TestDocsSectionRoutesArchitectureFromFirstSetup(t *testing.T) {
	mixed := instructions(t, scaffold(t, nil, choice.Selections{"idea_exists": true}))

	if !strings.Contains(mixed, "`docs/idea.md` for product intent") {
		t.Error("the agent should know when to consult the written idea")
	}
	written := instructions(t, scaffold(t, nil, choice.Selections{"architecture_exists": true}))
	if strings.Contains(written, "docs/idea.md") {
		t.Error("an unwritten idea does not need a separate pointer")
	}
	for _, policy := range []string{mixed, written} {
		if strings.Count(policy, "docs/architecture.md") != 1 ||
			!strings.Contains(policy, "Search `docs/` for design details. Find boundaries in `docs/architecture.md`.") {
			t.Errorf("the policy should offer direct search and one architecture route:\n%s", policy)
		}
	}
}

func TestFreshArchitectureStartsAsAMap(t *testing.T) {
	dir := scaffold(t, nil, nil)
	mapDoc := read(t, dir, "docs/architecture.md")
	for _, want := range []string{"## System map", "## Detailed design", "`architecture/`", "[product intent](idea.md)", "[decision log](decisions.md)", "entry points", "descriptive headings", "read independently"} {
		if !strings.Contains(mapDoc, want) {
			t.Errorf("architecture map is missing %q", want)
		}
	}
	if exists(dir, "docs/architecture") || strings.Contains(mapDoc, "Modules applied at scaffold time") {
		t.Error("the starter map should skip empty component docs and scaffold metadata")
	}
}

func TestDecisionLogStartsWithRoomForProjectDecisions(t *testing.T) {
	dir := scaffold(t, nil, nil)
	log := read(t, dir, "docs/decisions.md")
	if !strings.Contains(log, "| Date | Context | Decision | Consequences |") {
		t.Error("the decision log should capture why a project decision was needed and what it changes")
	}
	if strings.Contains(log, "Scaffolded") {
		t.Error("generator metadata should not appear as a project decision")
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
			"workflow":    "standard",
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
	dir := scaffold(t, axis.Ratings{"tooling": 5}, nil)

	if !exists(dir, ".claude/skills/writing-rules/SKILL.md") {
		t.Error("a plugin that ships skills should land as files in the project")
	}
	if strings.Contains(read(t, dir, ".claude/settings.json"), "hookify@") {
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
	if !strings.Contains(cautious, "approval for the approach") || strings.Contains(cautious, "Decide routine implementation") {
		t.Error("guided mode should ask for plan approval without the default approval rule")
	}
	if !strings.Contains(cautious, "Don't run tests") {
		t.Error("manual testing did not replace the Testing section")
	}

	// The combination the split exists for: decides freely, but runs nothing.
	mixed := instructions(t, scaffold(t, axis.Ratings{}, choice.Selections{
		"autonomy": "autonomous", "testing": "manual"}))
	if !strings.Contains(mixed, "Decide routine implementation") || strings.Contains(mixed, "approval for the approach") {
		t.Error("old Autonomous profiles should now use the default approval behavior")
	}
	if !strings.Contains(mixed, "Don't run tests") {
		t.Error("manual testing should still apply when autonomy is high")
	}
}

func TestBalancedWorkflowPreservesOwnerDecisions(t *testing.T) {
	out := instructions(t, scaffold(t, nil, choice.Selections{}))
	for _, required := range []string{"public behavior", "Ask the owner to choose", "within scope", "explicit approval", "checks run", "material gaps", "existing issue or plan"} {
		if !strings.Contains(out, required) {
			t.Errorf("default policy is missing %q", required)
		}
	}
}

func TestOwnerHandoffsAreGroundedAndActionable(t *testing.T) {
	for _, tc := range []struct {
		name    string
		choices choice.Selections
	}{
		{"standard", nil},
		{"guided without design interview", choice.Selections{"autonomy": "guided", "workflow": "minimal", "assistants": []string{"agents-md"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := instructions(t, scaffold(t, nil, tc.choices))
			for _, want := range []string{
				"diagnosis, fixes, and reruns within scope",
				"Continue independent work",
				"Check evidence before asking",
				"Briefly explain the goal, current behavior, and user-visible tradeoffs",
				"recommendation and material uncertainty",
				"only the question in the ask tool",
				"Hand back only work that requires the owner",
				"exact step",
				"what it unlocks",
			} {
				if !strings.Contains(policy, want) {
					t.Errorf("policy is missing %q", want)
				}
			}
		})
	}
}

func TestDefaultPolicyKeepsOnlyActionableInstructions(t *testing.T) {
	out := instructions(t, scaffold(t, nil, nil))
	if words := len(strings.Fields(out)); words > 155 {
		t.Errorf("default policy is %d words, want at most 155", words)
	}
	for _, redundant := range []string{"## Autonomy", "## Commands", "## Code", "<!--", "WORKFLOW.md", "docs/idea.md"} {
		if strings.Contains(out, redundant) {
			t.Errorf("default policy contains %q", redundant)
		}
	}
	full := instructions(t, scaffold(t, axis.Ratings{"frontend": 6}, choice.Selections{"testing": "full"}))
	if !strings.Contains(full, "broader test, build, and lint checks") || strings.Contains(full, "## Code") {
		t.Errorf("full verification should survive without duplicating the design skill:\n%s", full)
	}
}

func TestContextEstimateUsesGeneratedPolicy(t *testing.T) {
	dir := t.TempDir()
	s := newSession(t, dir)
	s.SetChoices(choice.Selections{"workflow": "minimal", "assistants": []string{"agents-md"}})
	p, err := s.Plan()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(&p); err != nil {
		t.Fatal(err)
	}
	if want := len(instructions(t, dir)) / 4; p.ContextTokens != want {
		t.Errorf("context estimate = %d, want %d from the generated policy", p.ContextTokens, want)
	}
}

func TestWorkflowPresetsInstallOnlyTheirSelectedSkills(t *testing.T) {
	standard := scaffold(t, nil, choice.Selections{"assistants": []string{"agents-md", "claude"}})
	codexSkill := read(t, standard, ".agents/skills/grill-me/SKILL.md")
	if claudeSkill := read(t, standard, ".claude/skills/grill-me/SKILL.md"); claudeSkill != codexSkill {
		t.Error("Codex and Claude should receive the same upstream skill")
	}
	if !strings.Contains(codexSkill, "Ask the questions one at a time.") {
		t.Error("standard did not install the standalone upstream interview skill")
	}
	const skillLicense = ".agents/skills/grill-me/LICENSE"
	if exists(standard, "licenses/mattpocock-skills.txt") {
		t.Error("the MIT notice should live in the skill directory")
	}
	guide := read(t, standard, "WORKFLOW.md")
	if !strings.Contains(guide, "62f43a18177be6ec82da242e59ffbc490a4c22ea") || !strings.Contains(guide, skillLicense) {
		t.Error("the guide should identify the pinned skill and link to its local license")
	}
	notice := read(t, standard, skillLicense)
	if !strings.Contains(notice, "MIT License") || !strings.Contains(notice, "Copyright (c) 2026 Matt Pocock") {
		t.Error("the skill should carry its upstream MIT notice")
	}
	if read(t, standard, ".claude/skills/grill-me/LICENSE") != notice {
		t.Error("Claude Code should receive the same license alongside its copy of the skill")
	}
	if settings := read(t, standard, ".claude/settings.json"); strings.Contains(settings, "commit-commands") || strings.Contains(settings, "feature-dev") {
		t.Error("the default workflow should not enable extra Claude plugins")
	}
	if exists(standard, "PROMPTS.md") {
		t.Error("standard should not generate the old ordered kickoff prompts")
	}
	codex := scaffold(t, nil, choice.Selections{"assistants": []string{"agents-md"}})
	if !exists(codex, ".agents/skills/grill-me/SKILL.md") || !exists(codex, skillLicense) || exists(codex, ".claude") {
		t.Error("Codex-only standard should get the interview skill without Claude files")
	}
	minimal := scaffold(t, nil, choice.Selections{"workflow": "minimal"})
	if exists(minimal, ".agents/skills/grill-me") || exists(minimal, ".claude/skills/grill-me") {
		t.Error("minimal workflow should add no workflow skills")
	}
}

func TestRetiredSuperpowersProfileUsesDesignInterview(t *testing.T) {
	dir := scaffold(t, nil, choice.Selections{"workflow": "superpowers", "assistants": []string{"agents-md", "claude"}})
	for _, root := range []string{".agents/skills", ".claude/skills"} {
		if !exists(dir, filepath.Join(root, "grill-me/SKILL.md")) || exists(dir, filepath.Join(root, "using-superpowers")) {
			t.Errorf("old Superpowers profile should install only the design interview in %s", root)
		}
	}
}

func TestWorkflowReferencesMatchProjectSelections(t *testing.T) {
	plain := read(t, scaffold(t, axis.Ratings{}, nil), "WORKFLOW.md")
	configured := read(t, scaffold(t, axis.Ratings{"frontend": 6, "backend": 4, "auth": 4, "data": 4, "infra": 5}, choice.Selections{
		"assistants": []string{"agents-md"}}), "WORKFLOW.md")
	for _, reference := range []string{"OpenAPI", "OWASP", "Evolutionary Database Design", "Operational Excellence", "Learn Responsive Design"} {
		if strings.Contains(plain, reference) || !strings.Contains(configured, reference) {
			t.Errorf("reference %q should appear only when selected", reference)
		}
	}
}

func TestWorkflowContextEstimateCountsEachSkillOnce(t *testing.T) {
	context := func(workflow string, assistants ...string) int {
		t.Helper()
		s := newSession(t, t.TempDir())
		s.SetRatings(axis.Ratings{})
		s.SetChoices(choice.Selections{"workflow": workflow, "assistants": assistants})
		p, err := s.Plan()
		if err != nil {
			t.Fatal(err)
		}
		return p.ContextTokens
	}
	if lean, standard := context("minimal", "agents-md"), context("standard", "agents-md"); standard <= lean {
		t.Errorf("standard should count interview skill metadata: minimal %d, standard %d", lean, standard)
	}
	for _, workflow := range []string{"standard"} {
		if solo, paired := context(workflow, "agents-md"), context(workflow, "agents-md", "claude"); solo != paired {
			t.Errorf("%s counted shared skill metadata more than once: Codex %d, both %d", workflow, solo, paired)
		}
	}
}

func TestDefaultWorkflowLeavesExtraReviewOptIn(t *testing.T) {
	plain := scaffold(t, nil, nil)
	const hookSkill = ".claude/skills/writing-rules/SKILL.md"
	if strings.Contains(read(t, plain, ".claude/settings.json"), "code-review@") || exists(plain, hookSkill) {
		t.Error("the default profile should leave the extra review plugin bundle off")
	}
	selected := scaffold(t, axis.Ratings{"tooling": 5}, nil)
	if !strings.Contains(read(t, selected, ".claude/settings.json"), "code-review@") || !exists(selected, hookSkill) {
		t.Error("the review setting should still enable the plugin bundle")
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

// Secondary adapters keep their native copies when used alongside the main hosts.
func TestMirroredInstructionsAreIdentical(t *testing.T) {
	dir := scaffold(t, axis.Ratings{}, choice.Selections{
		"assistants": []string{"agents-md", "claude", "cursor", "gemini"}})

	canonical := read(t, dir, "AGENTS.md")
	for _, mirror := range []string{".cursor/rules/project.mdc", "GEMINI.md"} {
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

func TestCodexAndClaudeShareCanonicalInstructions(t *testing.T) {
	none := scaffold(t, axis.Ratings{}, choice.Selections{"assistants": []string{}})
	if !exists(none, "AGENTS.md") {
		t.Error("with no assistant selected the document should stay at AGENTS.md")
	}

	for _, assistants := range [][]string{{"claude"}, {"claude", "agents-md"}, {"claude", "cursor"}} {
		dir := scaffold(t, axis.Ratings{}, choice.Selections{"assistants": assistants})
		entry := filepath.Join(dir, ".claude", "CLAUDE.md")
		importLine := strings.TrimSpace(read(t, dir, ".claude/CLAUDE.md"))
		if importLine != "@../AGENTS.md" {
			t.Errorf("assistants %v: Claude entry point should import the shared policy, got %q", assistants, importLine)
			continue
		}
		imported := filepath.Join(filepath.Dir(entry), strings.TrimPrefix(importLine, "@"))
		if _, err := os.Stat(imported); err != nil {
			t.Errorf("assistants %v: Claude policy import does not resolve: %v", assistants, err)
		}
	}
}
