package tui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"busypeople.tech/cli/internal/i18n"
)

// maxColumnWidth is the widest a column of a Table starts, before it is
// fitted to the screen.
const maxColumnWidth = 60

// minColumnWidth is the narrowest a column of a Table is shrunk to.
const minColumnWidth = 4

// cellGap is the space between two columns of a Table.
const cellGap = 2

// openKey opens the selected row, as Enter does.
const openKey = "o"

// Action is a key a Table reacts to on the selected row: Run gets the
// row's index in the rows given to the table (sorting and filtering keep
// it). Its binding's help shows in the help line.
type Action struct {
	Key key.Binding
	Run func(row int) tea.Cmd
	// Always runs it when no row is shown too, with row -1: a key about
	// the whole list.
	Always bool
	// Enabled, when set, tells whether it applies to the row (-1: no row);
	// when it doesn't, the key does nothing and leaves the help line.
	Enabled func(row int) bool
}

// RowsMsg adds rows to a Table, as a page of the list arrives; Done tells
// it was the last page.
type RowsMsg struct {
	Rows [][]string
	Done bool
}

// StatusMsg shows a short text in a Table's footer, in place of its row
// count, until the next key.
type StatusMsg struct {
	Text  string
	Level StatusLevel
}

// StatusLevel is how a StatusMsg is styled.
type StatusLevel int

// The levels of a StatusMsg.
const (
	// StatusInfo is informative (Theme.Info).
	StatusInfo StatusLevel = iota
	// StatusGood says something went well (Theme.Good).
	StatusGood
	// StatusBad is an error (Theme.Bad).
	StatusBad
)

// Table is a full-screen view of a list: the arrows move, / filters on
// every cell, s sorts by the next column and r reverses the order, Enter
// opens the row (OnOpen) or picks it (Chosen), Esc or q quits. Rows can
// arrive while it is open (Loading, RowsMsg).
type Table struct {
	env       Env
	keys      Keys
	help      help.Model
	title     string
	columns   []string
	rows      [][]string
	visible   []int
	table     table.Model
	filter    textinput.Model
	filtering bool
	sortCol   int
	desc      bool
	actions   []Action
	open      func(row int) tea.Cmd
	// enterOnly is that o does not do what Enter does.
	enterOnly bool
	preview   func(row int) tea.Cmd
	chosen    int
	loading   bool
	status    StatusMsg
	width     int
	height    int
}

// NewTable returns a table of rows, one cell per column.
func NewTable(env Env, columns []string, rows [][]string) *Table {
	t := &Table{
		env:     env,
		keys:    NewKeys(env.Locale),
		help:    help.New(),
		columns: columns,
		// A copy: RowsMsg appends to it, never to the caller's array.
		rows:    slices.Clone(rows),
		sortCol: -1,
		chosen:  -1,
		width:   env.Width,
		height:  env.Height,
	}
	t.help.Styles.ShortKey = env.Theme.Heading()
	t.help.Styles.ShortDesc = env.Theme.Faint()
	t.help.Styles.ShortSeparator = env.Theme.Faint()
	t.filter = textinput.New()
	t.filter.Prompt = "/ "
	t.table = table.New(table.WithFocused(true), table.WithStyles(table.Styles{
		Header:   env.Theme.Heading().PaddingRight(cellGap),
		Cell:     lipgloss.NewStyle().PaddingRight(cellGap),
		Selected: lipgloss.NewStyle().Foreground(env.Theme.Accent).Bold(true).Reverse(true),
	}))
	t.refresh()
	t.resize()
	return t
}

// Title sets the title drawn above the table.
func (t *Table) Title(title string) *Table {
	t.title = title
	t.resize()
	return t
}

// SetRows replaces the rows, from a model the table is part of (a list
// read again after a change): the cursor stays on the same row index,
// or the last row when there are fewer.
func (t *Table) SetRows(rows [][]string) {
	cursor := t.table.Cursor()
	t.rows = slices.Clone(rows)
	t.refresh()
	if n := len(t.visible); n > 0 {
		t.table.SetCursor(min(cursor, n-1))
	}
	t.resize()
}

// OnOpen sets what Enter does on a row, and o unless an action has it;
// without it, Enter picks the row and quits (see Chosen).
func (t *Table) OnOpen(open func(row int) tea.Cmd) *Table {
	t.open = open
	return t
}

// OpenHelp sets what the help line says Enter does, when it is something
// else than to open the row: o doesn't do it.
func (t *Table) OpenHelp(does string) *Table {
	t.enterOnly = true
	t.keys.Open.SetHelp(enterKey, does)
	return t
}

// NoOpen makes Enter do nothing, and leaves it out of the help line: for a
// list acted on by its actions only.
func (t *Table) NoOpen() *Table {
	t.keys.Open.SetEnabled(false)
	return t
}

// OnPreview sets what ctrl+o does on a row whose page Enter opens as
// Markdown (OnOpen): open it as a preview, its pictures drawn.
func (t *Table) OnPreview(preview func(row int) tea.Cmd) *Table {
	t.preview = preview
	t.keys.Open.SetHelp("enter", t.env.Locale.Get("markdown"))
	return t
}

// Actions adds keys acting on the selected row. An action takes its key
// from the table's sort keys (s sorts, r reverses), which then no longer
// do it nor show in the help line; quit, filter and open keep theirs.
func (t *Table) Actions(actions ...Action) *Table {
	t.actions = append(t.actions, actions...)
	for _, a := range actions {
		for _, k := range a.Key.Keys() {
			for _, b := range []*key.Binding{&t.keys.Sort, &t.keys.Reverse} {
				if slices.Contains(b.Keys(), k) {
					b.SetEnabled(false)
				}
			}
		}
	}
	return t
}

// Loading tells that more rows will come, through RowsMsg.
func (t *Table) Loading() *Table {
	t.loading = true
	return t
}

// Chosen returns the row Enter picked, as its index in the rows given;
// ok is false when the user quit without picking one.
func (t *Table) Chosen() (int, bool) {
	return t.chosen, t.chosen >= 0
}

// Selected returns the index of the selected row in the rows given; ok
// is false when no row is shown.
func (t *Table) Selected() (int, bool) {
	cursor := t.table.Cursor()
	if cursor < 0 || cursor >= len(t.visible) {
		return -1, false
	}
	return t.visible[cursor], true
}

// Select moves the cursor to row, an index in the rows given, when it is
// shown.
func (t *Table) Select(row int) {
	if i := slices.Index(t.visible, row); i >= 0 {
		t.table.SetCursor(i)
	}
}

// Visible returns the rows shown, filtered and sorted, as indexes in the
// rows given.
func (t *Table) Visible() []int {
	return slices.Clone(t.visible)
}

// Init starts nothing.
func (t *Table) Init() tea.Cmd {
	return nil
}

// Update handles keys, resizes and rows arriving.
func (t *Table) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		t.width, t.height = msg.Width, msg.Height
		t.resize()
		return t, nil
	case RowsMsg:
		t.rows = append(t.rows, msg.Rows...)
		t.loading = !msg.Done
		t.refresh()
		t.resize()
		return t, nil
	case StatusMsg:
		t.status = msg
		return t, nil
	case tea.KeyPressMsg:
		t.status = StatusMsg{}
		if t.filtering {
			return t, t.updateFilter(msg)
		}
		return t, t.updateKey(msg)
	}
	var cmd tea.Cmd
	t.table, cmd = t.table.Update(msg)
	return t, cmd
}

// View draws the title, the table, the filter and the help line, on the
// whole screen.
func (t *Table) View() tea.View {
	var sb strings.Builder
	if t.title != "" {
		sb.WriteString(t.env.Theme.Heading().Render(t.title))
		sb.WriteString("\n")
	}
	sb.WriteString(t.table.View())
	sb.WriteString("\n")
	if t.filtering || t.filter.Value() != "" {
		sb.WriteString(t.filter.View())
		sb.WriteString("\n")
	}
	sb.WriteString(t.footer())
	v := tea.NewView(sb.String())
	v.AltScreen = true
	return v
}

// opening is the binding that opens the selected row, or picks it.
func (t *Table) opening() key.Binding {
	open := t.keys.Open
	if t.open == nil || t.enterOnly || slices.ContainsFunc(t.actions, func(a Action) bool {
		return slices.Contains(a.Key.Keys(), openKey)
	}) {
		return open
	}
	open.SetKeys(enterKey, openKey)
	open.SetHelp(enterKey+"/"+openKey, open.Help().Desc)
	return open
}

func (t *Table) updateFilter(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		t.filtering = false
		t.filter.Blur()
		t.filter.SetValue("")
	case enterKey:
		t.filtering = false
		t.filter.Blur()
	default:
		var cmd tea.Cmd
		t.filter, cmd = t.filter.Update(msg)
		t.refresh()
		return cmd
	}
	t.refresh()
	t.resize()
	return nil
}

func (t *Table) updateKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.String() == "esc" && t.filter.Value() != "":
		t.filter.SetValue("")
		t.refresh()
		t.resize()
		return nil
	case key.Matches(msg, t.keys.Quit):
		return tea.Quit
	case key.Matches(msg, t.keys.Filter):
		t.filtering = true
		t.resize()
		return t.filter.Focus()
	case key.Matches(msg, t.keys.Sort):
		t.sortCol++
		if t.sortCol >= len(t.columns) {
			t.sortCol = -1
		}
		t.refresh()
		return nil
	case key.Matches(msg, t.keys.Reverse):
		if t.sortCol >= 0 {
			t.desc = !t.desc
			t.refresh()
		}
		return nil
	case key.Matches(msg, t.opening()):
		row, ok := t.Selected()
		if !ok {
			return nil
		}
		if t.open != nil {
			return t.open(row)
		}
		t.chosen = row
		return tea.Quit
	case t.preview != nil && key.Matches(msg, t.keys.Preview):
		if row, ok := t.Selected(); ok {
			return t.preview(row)
		}
		return nil
	}
	for _, a := range t.actions {
		if key.Matches(msg, a.Key) {
			if row, ok := t.applies(a); ok {
				return a.Run(row)
			}
			return nil
		}
	}
	var cmd tea.Cmd
	t.table, cmd = t.table.Update(msg)
	return cmd
}

// refresh filters and sorts the rows, and keeps the selected row selected.
func (t *Table) refresh() {
	selected, hadSelection := t.Selected()
	needle := strings.ToLower(t.filter.Value())
	t.visible = t.visible[:0]
	for i, row := range t.rows {
		if needle == "" || slices.ContainsFunc(row, func(c string) bool {
			return strings.Contains(strings.ToLower(c), needle)
		}) {
			t.visible = append(t.visible, i)
		}
	}
	if t.sortCol >= 0 {
		slices.SortStableFunc(t.visible, func(a, b int) int {
			c := compareCells(t.env.Locale, t.rows[a][t.sortCol], t.rows[b][t.sortCol])
			if t.desc {
				return -c
			}
			return c
		})
	}
	rows := make([]table.Row, len(t.visible))
	for i, index := range t.visible {
		rows[i] = t.rows[index]
	}
	t.table.SetColumns(t.tableColumns())
	t.table.SetRows(rows)
	cursor := 0
	if hadSelection {
		if i := slices.Index(t.visible, selected); i >= 0 {
			cursor = i
		}
	}
	t.table.SetCursor(cursor)
}

// resize fits the table to the screen: its height between the title and
// the help line, and its columns shrunk, widest first, when they don't fit.
func (t *Table) resize() {
	if t.height > 0 {
		chrome := 1
		if t.title != "" {
			chrome++
		}
		if t.filtering || t.filter.Value() != "" {
			chrome++
		}
		t.table.SetHeight(max(t.height-chrome, 2))
	}
	t.table.SetColumns(t.tableColumns())
	if t.width > 0 {
		t.table.SetWidth(t.width)
		t.filter.SetWidth(max(t.width-4, 10))
	}
}

func (t *Table) tableColumns() []table.Column {
	widths := t.fitWidths(t.naturalWidths())
	cols := make([]table.Column, len(t.columns))
	for i, title := range t.columns {
		if i == t.sortCol {
			if t.desc {
				title += " ↓"
			} else {
				title += " ↑"
			}
		}
		cols[i] = table.Column{Title: title, Width: widths[i]}
	}
	return cols
}

// naturalWidths are the widths of the columns' widest cells, their titles
// with room for the sort arrow.
func (t *Table) naturalWidths() []int {
	widths := make([]int, len(t.columns))
	for i, title := range t.columns {
		widths[i] = lipgloss.Width(title) + 2
		for _, row := range t.rows {
			widths[i] = max(widths[i], min(lipgloss.Width(row[i]), maxColumnWidth))
		}
	}
	return widths
}

// fitWidths shrinks the widest columns until the table fits the screen.
func (t *Table) fitWidths(widths []int) []int {
	if t.width <= 0 {
		return widths
	}
	for sum(widths)+cellGap*len(widths) > t.width {
		widest := 0
		for i, w := range widths {
			if w > widths[widest] {
				widest = i
			}
		}
		if widths[widest] <= minColumnWidth {
			break
		}
		widths[widest]--
	}
	return widths
}

func (t *Table) footer() string {
	loc := t.env.Locale
	status := loc.Get("%d of %d", len(t.visible), len(t.rows))
	if t.loading {
		status += " · " + loc.Get("loading…")
	}
	line := t.env.Theme.Faint().Render(status)
	if t.status.Text != "" {
		line = statusStyle(t.env.Theme, t.status.Level).Render(t.status.Text)
	}
	bindings := []key.Binding{t.keys.Quit, t.keys.Filter, t.keys.Sort}
	if t.sortCol >= 0 {
		bindings = append(bindings, t.keys.Reverse)
	}
	bindings = append(bindings, t.opening())
	for _, a := range t.actions {
		if _, ok := t.applies(a); ok {
			bindings = append(bindings, a.Key)
		}
	}
	if t.preview != nil {
		bindings = append(bindings, t.keys.Preview)
	}
	line += "  " + t.help.ShortHelpView(bindings)
	if t.width > 0 {
		line = ansi.Truncate(line, t.width, "…")
	}
	return line
}

// applies returns the row action a would run on (-1 for none), and
// whether it runs: on a selected row, or without one when Always, and
// when Enabled allows it.
func (t *Table) applies(a Action) (int, bool) {
	row, ok := t.Selected()
	if !ok {
		row = -1
	}
	if !ok && !a.Always {
		return row, false
	}
	return row, a.Enabled == nil || a.Enabled(row)
}

// statusStyle is the style of a status's level.
func statusStyle(theme Theme, level StatusLevel) lipgloss.Style {
	switch level {
	case StatusGood:
		return theme.Good()
	case StatusBad:
		return theme.Bad()
	case StatusInfo:
		return theme.Info()
	}
	return theme.Info()
}

// compareCells compares two cells as numbers when both are, as text
// without case otherwise.
func compareCells(loc i18n.Locale, a, b string) int {
	fa, errA := strconv.ParseFloat(strings.TrimPrefix(a, "#"), 64)
	fb, errB := strconv.ParseFloat(strings.TrimPrefix(b, "#"), 64)
	if errA == nil && errB == nil {
		return cmp.Compare(fa, fb)
	}
	// Dates sort by when they are, after the cells that have none.
	ta, dateA := i18n.ParseMoment(loc, a)
	tb, dateB := i18n.ParseMoment(loc, b)
	switch {
	case dateA && !dateB:
		return 1
	case dateB && !dateA:
		return -1
	}
	return cmp.Or(ta.Compare(tb), cmp.Compare(strings.ToLower(a), strings.ToLower(b)))
}

func sum(values []int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}
