package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	establish "github.com/jightning/establish-ai"
	"github.com/jightning/establish-ai/internal/registry"
	"github.com/jightning/establish-ai/internal/session"
)

func TestReviewShortcutKeepsAssistantChoiceAndSkipsOptionalPages(t *testing.T) {
	s := demoSession(t)
	m := newAppModel(s)
	m.Update(tea.WindowSizeMsg{Width: 96, Height: 30})
	_, next := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m.Update(next())
	if m.current().kind != kindChoices {
		t.Fatal("project confirmation should take users to assistant selection first")
	}
	if !strings.Contains(m.View(), "ctrl+r review") {
		t.Fatal("the review shortcut should be visible before optional setup")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // Add Codex.
	m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // Deselect Claude Code.
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	preview, ok := m.current().screen.(*previewScreen)
	if !ok {
		t.Fatal("the shortcut should open the preview")
	}
	if preview.planErr != nil || !strings.Contains(m.View(), "AGENTS.md") || strings.Contains(m.View(), ".claude/") {
		t.Errorf("preview should show the Codex-only plan:\n%s", m.View())
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.current().kind != kindChoices || !strings.Contains(m.View(), "[x] Codex") {
		t.Errorf("going back should preserve the chosen assistant:\n%s", m.View())
	}
}

func TestSetupShowsUserChoicesWithoutInternalModuleNames(t *testing.T) {
	shots := Screenshots(demoSession(t), 96, 30)
	for _, shot := range shots {
		for _, hidden := range []string{"modules:", "workflow-standard", "Superpowers", "Autonomous"} {
			if strings.Contains(shot.Body, hidden) {
				t.Errorf("%s shows %q", shot.Title, hidden)
			}
		}
	}
}

func demoSession(t *testing.T) *session.Session {
	t.Helper()
	reg, err := registry.Load(establish.Templates(), "")
	if err != nil {
		t.Fatalf("loading registry: %v", err)
	}
	s, err := session.New(reg, t.TempDir())
	if err != nil {
		t.Fatalf("creating session: %v", err)
	}
	return s
}

// Screens must never draw wider than the space they are given. A row that
// overflows pushes into the description panel and corrupts it.
func TestScreensFitTheirWidth(t *testing.T) {
	s := demoSession(t)

	for _, size := range []struct{ w, h int }{{96, 30}, {120, 40}, {80, 24}, {60, 20}} {
		for _, shot := range Screenshots(s, size.w, size.h) {
			for i, line := range strings.Split(shot.Body, "\n") {
				if n := visibleLen(line); n > size.w {
					t.Errorf("%s at %dx%d: line %d is %d wide, over %d",
						shot.Title, size.w, size.h, i, n, size.w)
				}
			}
		}
	}
}

// At a normal terminal size nothing should need truncating. Truncation is a
// safety net for narrow terminals, not the expected rendering.
func TestNothingIsTruncatedAtNormalWidth(t *testing.T) {
	for _, shot := range Screenshots(demoSession(t), 96, 30) {
		if strings.Contains(shot.Body, "…") {
			t.Errorf("%s truncates content at 96 columns:\n%s", shot.Title, shot.Body)
		}
	}
}

// Every screen must explain the focused option. Without the panel the wizard
// shows names with no indication of what choosing them does.
func TestEveryScreenExplainsTheFocusedOption(t *testing.T) {
	shots := Screenshots(demoSession(t), 96, 30)
	if len(shots) < 3 {
		t.Fatalf("expected ratings plus at least two choice pages, got %d screens", len(shots))
	}

	for _, shot := range shots {
		body := strings.ToLower(shot.Body)
		if !strings.Contains(body, "adds") && !strings.Contains(body, "no ") && !strings.Contains(body, "turn this on") {
			t.Errorf("%s shows no description panel:\n%s", shot.Title, shot.Body)
		}
	}
}

// The bug this guards: an axis level with no label rendered as a bare number,
// so the wizard offered "None, Required, 6".
func TestRatingsShowNoBareNumbers(t *testing.T) {
	body := Screenshots(demoSession(t), 96, 30)[0].Body
	for _, digit := range []string{" 4 ", " 5 ", " 6 ", " 7 "} {
		if strings.Contains(body, digit) {
			t.Errorf("ratings screen shows a raw threshold %q, meaning a level is unnamed:\n%s", digit, body)
		}
	}
}

// TestPrintScreens is a viewer, not an assertion. Run it with -v to look at
// the wizard without a terminal:
//
//	make screens
func TestPrintScreens(t *testing.T) {
	if !testing.Verbose() {
		t.Skip("run with -v to print the screens")
	}
	for _, shot := range Screenshots(demoSession(t), 96, 30) {
		t.Logf("\n=== %s ===\n%s", shot.Title, shot.Body)
	}
}

// Every screen must show its own way forward. A wizard that only advances on a
// keypress nobody mentioned strands people on the first screen.
func TestEveryScreenShowsAWayForward(t *testing.T) {
	for _, shot := range Screenshots(demoSession(t), 96, 30) {
		if !strings.Contains(shot.Body, "[ Continue ]") && !strings.Contains(shot.Body, "[ Next:") {
			t.Errorf("%s has no Continue or Next row:\n%s", shot.Title, shot.Body)
		}
	}
}

// The panel is styled line by line. Styling a whole paragraph and then wrapping
// it puts the colour start on the first line and the reset on the last, so
// every line between them fell back to the terminal's default foreground.
func TestPanelStylesEachLineSeparately(t *testing.T) {
	long := "This description is deliberately long enough to wrap across several " +
		"lines in a narrow panel, which is exactly the case that used to lose its " +
		"colour partway through and turn white."

	lines := renderPanel([]panelBlock{
		{text: "Heading", style: panelHeadStyle},
		{text: long, style: panelStyle},
	}, 30)

	if len(lines) < 5 {
		t.Fatalf("expected the long block to wrap, got %d lines", len(lines))
	}
	for i, line := range lines {
		if strings.Contains(line, "\n") {
			t.Errorf("line %d contains a newline, so it was styled before wrapping: %q", i, line)
		}
		if visibleLen(line) > 30 {
			t.Errorf("line %d is %d wide, over the 30 wide panel", i, visibleLen(line))
		}
	}
}
