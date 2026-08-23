package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jightning/establish-ai/internal/choice"
	"github.com/jightning/establish-ai/internal/planview"
	"github.com/jightning/establish-ai/internal/session"
)

// choicesScreen asks the questions a rating cannot express: toggles, one-of
// lists, and any-of lists.
//
// Choices are split into pages by their declared group. Stack lists are long
// and mean nothing to someone who has not picked a stack yet, so they sit on an
// Advanced page instead of in the first thing a new user sees.
//
// Like the ratings screen it names no specific choice. It iterates
// Registry.Choices and renders each by its declared type.
type choicesScreen struct {
	sess *session.Session

	page int
	row  int
	col  int
	// contentWidth is remembered from the last render so navigation and drawing
	// agree on how many checkboxes share a line.
	contentWidth int

	planErr error
	modules string
	summary string
	cost    string
	work    string
}

// pages are shown in this order. A group with no choices is skipped.
var choicePages = []struct {
	group string
	title string
}{
	{choice.GroupBasic, "Basic"},
	{choice.GroupAdvanced, "Stack"},
	{choice.GroupPlatform, "Platform"},
}

func newChoicesScreen(sess *session.Session) *choicesScreen {
	s := &choicesScreen{sess: sess}
	s.recompute()
	return s
}

func (s *choicesScreen) Title() string {
	pages := s.pages()
	if len(pages) == 0 {
		return "Choices"
	}
	s.page = clampInt(s.page, 0, len(pages)-1)
	return "Choices · " + pages[s.page].title
}

func (s *choicesScreen) Help() string {
	if len(s.pages()) > 1 {
		return "↑/↓ select · ←/→ move · enter change · tab page · esc back"
	}
	return "↑/↓ select · ←/→ move · enter change · esc back"
}

// pages returns only the groups that actually have choices.
func (s *choicesScreen) pages() []struct {
	group string
	title string
} {
	if s.sess == nil || s.sess.Registry == nil {
		return nil
	}
	var out []struct {
		group string
		title string
	}
	for _, p := range choicePages {
		for _, c := range s.sess.Registry.Choices {
			if c.Page() == p.group {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// A cell is one focusable control. A row is a line of them: bool and enum
// choices occupy a row alone, while a multi choice wraps its values across
// several rows so twelve languages read as a compact grid rather than twelve
// lines of "no  yes".
type choiceRow struct {
	choice choice.Choice
	value  string
	isHead bool
	// isNext marks the action row that ends every page. It is a row rather than
	// a bare key binding so the way forward is visible on screen.
	isNext bool
	// isBack marks the second button on that row.
	isBack bool
}

// gridIndent is the left margin checkbox rows are drawn with. perRow must
// subtract it, or a row is laid out one cell wider than it can be drawn.
const gridIndent = 2

// perRow is how many checkboxes fit on one line at the given content width.
func perRow(c choice.Choice, width int) int {
	// Measure what is drawn, which is the label, not the id. They differ
	// whenever a value has a friendlier name than its identifier.
	longest := 0
	for _, v := range c.Values {
		if n := len([]rune(c.LabelFor(v.ID))); n > longest {
			longest = n
		}
	}
	cellWidth := longest + 6
	n := (width - gridIndent) / cellWidth
	if n < 1 {
		return 1
	}
	if n > 4 {
		return 4
	}
	return n
}

// grid lays the current page out as rows of cells.
func (s *choicesScreen) grid(width int) [][]choiceRow {
	pages := s.pages()
	if len(pages) == 0 {
		return nil
	}
	s.page = clampInt(s.page, 0, len(pages)-1)
	group := pages[s.page].group

	var rows [][]choiceRow
	for _, c := range s.sess.Registry.Choices {
		if c.Page() != group {
			continue
		}
		if c.Kind != choice.KindMulti {
			rows = append(rows, []choiceRow{{choice: c}})
			continue
		}

		rows = append(rows, []choiceRow{{choice: c, isHead: true}})
		n := perRow(c, width)
		var line []choiceRow
		for _, v := range c.Values {
			line = append(line, choiceRow{choice: c, value: v.ID})
			if len(line) == n {
				rows = append(rows, line)
				line = nil
			}
		}
		if len(line) > 0 {
			rows = append(rows, line)
		}
	}
	return append(rows, []choiceRow{{isNext: true}, {isNext: true, isBack: true}})
}

// move walks the grid, skipping heading rows.
func (s *choicesScreen) move(dRow, dCol int) {
	rows := s.grid(s.contentWidth)
	if len(rows) == 0 {
		return
	}

	if dRow != 0 {
		for i := 0; i < len(rows); i++ {
			s.row = clampInt(s.row+dRow, 0, len(rows)-1)
			if !rows[s.row][0].isHead {
				break
			}
			if s.row == 0 || s.row == len(rows)-1 {
				dRow = -dRow
			}
		}
	}
	s.row = clampInt(s.row, 0, len(rows)-1)
	s.col = clampInt(s.col+dCol, 0, len(rows[s.row])-1)
}

// focused returns the cell under the cursor.
func (s *choicesScreen) focused() (choiceRow, bool) {
	rows := s.grid(s.contentWidth)
	if len(rows) == 0 {
		return choiceRow{}, false
	}
	s.row = clampInt(s.row, 0, len(rows)-1)
	s.col = clampInt(s.col, 0, len(rows[s.row])-1)
	return rows[s.row][s.col], true
}

func (s *choicesScreen) recompute() {
	p, err := s.sess.Plan()
	s.planErr = err
	if err != nil {
		s.modules, s.summary, s.cost, s.work = "", "", "", ""
		return
	}
	s.modules = planview.Modules(p)
	s.summary = planview.Summary(p)
	s.cost = planview.ContextCost(p)
	s.work = planview.WorkProfile(p)
}

func (s *choicesScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}

	cell, ok := s.focused()
	if !ok {
		if key.String() == "enter" {
			return s, navCmd(navAdvance)
		}
		return s, nil
	}

	// Left and right move within a multi choice's grid, and change the value of
	// anything that has only one cell on its line. Space always toggles.
	multi := cell.choice.Kind == choice.KindMulti

	switch key.String() {
	case "up", "k":
		s.move(-1, 0)
	case "down", "j":
		s.move(1, 0)
	case "left", "h":
		if multi || cell.isNext {
			s.move(0, -1)
		} else {
			s.change(cell, -1)
		}
	case "right", "l":
		if multi || cell.isNext {
			s.move(0, 1)
		} else {
			s.change(cell, 1)
		}
	case "enter", " ", "x":
		if cell.isNext {
			if cell.isBack {
				if s.page > 0 {
					s.turnPage(-1)
					break
				}
				return s, navCmd(navBack)
			}
			if s.onLastPage() {
				return s, navCmd(navAdvance)
			}
			s.turnPage(1)
			break
		}
		s.cycle(cell)
	case "tab":
		s.turnPage(1)
	}

	s.settle()
	return s, nil
}

// onLastPage reports whether there are no further choice pages.
func (s *choicesScreen) onLastPage() bool {
	return s.page >= len(s.pages())-1
}

// actionLabels names the buttons at the bottom of the current page.
//
// Continue comes first because it is what someone wants nearly every time, and
// on a paged screen both directions move through pages before leaving.
func (s *choicesScreen) actionLabels() []string {
	pages := s.pages()

	forward := "Continue"
	if !s.onLastPage() {
		forward = "Next: " + pages[s.page+1].title
	}
	back := "Back"
	if s.page > 0 {
		back = "Back: " + pages[s.page-1].title
	}
	return []string{forward, back}
}

// cycle advances the focused control by one, wrapping.
//
// Enter is a single button, so an enum has to wrap or its last value would be a
// dead end using the key the footer advertises.
func (s *choicesScreen) cycle(cell choiceRow) {
	c := cell.choice
	if c.Kind == choice.KindEnum {
		ids := c.ValueIDs()
		current, _ := s.sess.Choices[c.ID].(string)
		index := 0
		for i, v := range ids {
			if v == current {
				index = i
			}
		}
		s.sess.Choose(c.ID, ids[(index+1)%len(ids)])
		s.recompute()
		return
	}
	s.change(cell, 1)
}

// settle keeps the cursor on a real control after any change.
func (s *choicesScreen) settle() {
	rows := s.grid(s.contentWidth)
	if len(rows) == 0 {
		return
	}
	s.row = clampInt(s.row, 0, len(rows)-1)
	if rows[s.row][0].isHead {
		s.move(1, 0)
		return
	}
	s.col = clampInt(s.col, 0, len(rows[s.row])-1)
}

func (s *choicesScreen) turnPage(delta int) {
	pages := s.pages()
	if len(pages) < 2 {
		return
	}
	s.page = (s.page + delta + len(pages)) % len(pages)
	s.row, s.col = 0, 0
	s.settle()
}

// change applies one keypress to the focused cell, by its own type.
func (s *choicesScreen) change(cell choiceRow, delta int) {
	if cell.isHead || cell.isNext {
		return
	}
	c := cell.choice

	switch c.Kind {
	case choice.KindBool:
		current, _ := s.sess.Choices[c.ID].(bool)
		s.sess.Choose(c.ID, !current)

	case choice.KindEnum:
		current, _ := s.sess.Choices[c.ID].(string)
		ids := c.ValueIDs()
		index := 0
		for i, v := range ids {
			if v == current {
				index = i
			}
		}
		s.sess.Choose(c.ID, ids[clampInt(index+delta, 0, len(ids)-1)])

	case choice.KindMulti:
		selected, _ := s.sess.Choices[c.ID].([]string)
		next := make([]string, 0, len(selected)+1)
		found := false
		for _, v := range selected {
			if v == cell.value {
				found = true
				continue
			}
			next = append(next, v)
		}
		if !found {
			next = append(next, cell.value)
		}
		s.sess.Choose(c.ID, next)
	}
	s.recompute()
}

func (s *choicesScreen) View(width, height int) string {
	width = clampMin(width, minWidth)
	height = clampMin(height, minHeight)

	s.contentWidth = contentWidthFor(width)
	rows := s.grid(s.contentWidth)
	if len(rows) == 0 {
		return sizedBox(subtleStyle.Render("The registry defines no choices."), width, height)
	}
	s.settle()

	labelWidth := 0
	for _, line := range rows {
		if line[0].isHead || line[0].isNext || line[0].choice.Kind == choice.KindMulti {
			continue
		}
		if n := len([]rune(line[0].choice.Label)); n > labelWidth {
			labelWidth = n
		}
	}

	var body strings.Builder
	for r, line := range rows {
		body.WriteString(s.renderLine(line, labelWidth, r))
		body.WriteByte('\n')
	}

	body.WriteByte('\n')
	if s.planErr != nil {
		body.WriteString(errorStyle.Render("plan error: " + s.planErr.Error()))
	} else {
		body.WriteString(renderSummary(s.modules, s.summary, s.cost, s.work, s.contentWidth))
	}

	cell, _ := s.focused()
	return sizedBox(splitColumns(body.String(), renderPanel(s.panel(cell), panelWidth(width)), width, height), width, height)
}

// contentWidthFor is how much room the left column has, mirroring splitColumns.
func contentWidthFor(width int) int {
	panelWidth := width / 3
	if panelWidth > 44 {
		panelWidth = 44
	}
	if width < 72 || panelWidth < 18 {
		return width
	}
	return width - panelWidth - 3
}

func (s *choicesScreen) renderLine(line []choiceRow, labelWidth, r int) string {
	first := line[0]

	if first.isNext {
		selected := 0
		if r == s.row {
			selected = s.col
		}
		return "\n" + renderActions(s.actionLabels(), selected, r == s.row)
	}

	if first.isHead {
		prefix := ""
		if r > 0 {
			prefix = "\n"
		}
		return prefix + panelHeadStyle.Render(first.choice.Label)
	}

	c := first.choice
	switch c.Kind {
	case choice.KindBool:
		on, _ := s.sess.Choices[c.ID].(bool)
		return renderToggle(c.Label, labelWidth, on, r == s.row)

	case choice.KindEnum:
		current, _ := s.sess.Choices[c.ID].(string)
		ids := c.ValueIDs()
		labels := make([]string, 0, len(ids))
		index := 0
		for i, id := range ids {
			labels = append(labels, c.LabelFor(id))
			if id == current {
				index = i
			}
		}
		return renderSegments(c.Label, labelWidth, labels, index, r == s.row)

	default:
		selected, _ := s.sess.Choices[c.ID].([]string)
		cellWidth := 0
		for _, v := range c.Values {
			if n := len([]rune(c.LabelFor(v.ID))); n+6 > cellWidth {
				cellWidth = n + 6
			}
		}

		var b strings.Builder
		b.WriteString("  ")
		for col, cell := range line {
			on := false
			for _, v := range selected {
				if v == cell.value {
					on = true
				}
			}
			b.WriteString(renderCheckbox(c.LabelFor(cell.value), cellWidth, on, r == s.row && col == s.col))
		}
		return b.String()
	}
}

// panel explains the focused choice, and what the value under the cursor does.
func (s *choicesScreen) panel(cell choiceRow) []panelBlock {
	if cell.isNext {
		labels := s.actionLabels()
		if cell.isBack {
			where := "Return to the ratings. Nothing you have set here is lost."
			if s.page > 0 {
				where = "Go back a page. Nothing you have set here is lost."
			}
			return []panelBlock{
				{text: labels[1], style: panelHeadStyle},
				{text: where, style: panelStyle},
			}
		}
		what := "Review the exact list of files before anything is written."
		if !s.onLastPage() {
			what = "More options, grouped so the first screen stays short."
		}
		return []panelBlock{
			{text: labels[0], style: panelHeadStyle},
			{text: what, style: panelStyle},
		}
	}

	c := cell.choice
	if c.ID == "" {
		return nil
	}

	blocks := []panelBlock{
		{text: c.Label, style: panelHeadStyle},
		{text: c.Help, style: panelStyle},
	}

	switch c.Kind {
	case choice.KindEnum:
		current, _ := s.sess.Choices[c.ID].(string)
		if v, ok := c.Value(current); ok && v.Help != "" {
			blocks = append(blocks,
				panelBlock{text: c.LabelFor(current), style: selectedStyle},
				panelBlock{text: v.Help, style: panelStyle})
		}
	case choice.KindMulti:
		if v, ok := c.Value(cell.value); ok && v.Help != "" {
			blocks = append(blocks,
				panelBlock{text: c.LabelFor(cell.value), style: selectedStyle},
				panelBlock{text: v.Help, style: panelStyle})
		}
	}
	return blocks
}
