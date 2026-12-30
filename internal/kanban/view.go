package kanban

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/tui"
)

// minColumnWidth is the narrowest a column is drawn; narrower screens
// show fewer columns and scroll.
const minColumnWidth = 26

// cardHeight is the lines of a card: its number and name, then its
// assignee, due date and labels.
const cardHeight = 2

// Store loads the tasks of the columns and saves the moves.
type Store interface {
	// Load returns the first limit tasks of a column, and whether it has
	// more.
	Load(ctx context.Context, column string, limit int) ([]Task, bool, error)
	// Move saves a move: the task's place and status, or its completion
	// for a move to CompletedColumn.
	Move(ctx context.Context, m Move) error
}

// Options are what the view shows.
type Options struct {
	Title    string
	Columns  []Column
	Statuses []Status
	// People names the assignees, by id.
	People map[uuid.UUID]string
}

// View is the interactive board: the arrows (or h, j, k, l) select a card,
// Shift with them (or H, J, K, L) moves it to the next column or up and
// down its own, 1 to 9 move it to that column, Enter shows it, m shows
// more of the column, r reloads, q quits. A move shows at once and is
// undone when the server refuses it.
type View struct {
	ctx      context.Context // the store's calls end with the view
	env      tui.Env
	store    Store
	opts     Options
	statuses map[string]Status
	keys     viewKeys
	help     help.Model
	cols     []columnState
	col      int
	busy     bool
	detail   bool
	ask      *Move
	message  string
	failed   bool
	width    int
	height   int
}

// New returns the board's view, which loads its columns once run.
func New(ctx context.Context, env tui.Env, store Store, opts Options) *View {
	v := &View{
		ctx:      ctx,
		env:      env,
		store:    store,
		opts:     opts,
		statuses: StatusesByID(opts.Statuses),
		keys:     newViewKeys(env),
		help:     help.New(),
		width:    env.Width,
		height:   env.Height,
	}
	v.help.Styles.ShortKey = env.Theme.Heading()
	v.help.Styles.ShortDesc = env.Theme.Faint()
	v.help.Styles.ShortSeparator = env.Theme.Faint()
	for _, c := range opts.Columns {
		v.cols = append(v.cols, columnState{Column: c, limit: PageSize, loading: true})
	}
	return v
}

// Tasks returns the tasks each column shows, by column id.
func (v *View) Tasks() map[string][]Task {
	out := make(map[string][]Task, len(v.cols))
	for _, c := range v.cols {
		out[c.ID] = slices.Clone(c.tasks)
	}
	return out
}

// Selected returns the selected column and card (its index, -1 when the
// column is empty).
func (v *View) Selected() (string, int) {
	if len(v.cols) == 0 {
		return "", -1
	}
	c := v.cols[v.col]
	if len(c.tasks) == 0 {
		return c.ID, -1
	}
	return c.ID, c.row
}

// Message returns the line the view shows under the board: the last
// error or notice.
func (v *View) Message() string {
	return v.message
}

// Init loads every column.
func (v *View) Init() tea.Cmd {
	cmds := make([]tea.Cmd, len(v.cols))
	for i := range v.cols {
		cmds[i] = v.load(i)
	}
	return tea.Batch(cmds...)
}

// Update handles keys, resizes, columns loaded and moves saved.
func (v *View) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		v.width, v.height = msg.Width, msg.Height
	case loadedMsg:
		v.loaded(msg)
	case movedMsg:
		return v, v.moved(msg)
	case tea.KeyPressMsg:
		return v, v.key(msg)
	}
	return v, nil
}

// View draws the board, or the selected card's details, and the help line.
func (v *View) View() tea.View {
	var sb strings.Builder
	sb.WriteString(v.env.Theme.Heading().Render(v.opts.Title))
	if first, shown, _ := v.visibleColumns(); !v.detail && shown < len(v.cols) {
		sb.WriteString(v.env.Theme.Faint().Render(v.env.Locale.Get(
			" · columns %d-%d of %d", first+1, first+shown, len(v.cols),
		)))
	}
	sb.WriteString("\n")
	if v.detail {
		sb.WriteString(v.details())
	} else {
		sb.WriteString(v.board())
	}
	sb.WriteString("\n")
	sb.WriteString(v.footer())
	out := tea.NewView(sb.String())
	out.AltScreen = true
	return out
}

type columnState struct {
	Column

	tasks   []Task
	row     int
	limit   int
	more    bool
	loading bool
	seq     int
}

type loadedMsg struct {
	col   int
	seq   int
	tasks []Task
	more  bool
	err   error
}

type movedMsg struct {
	move   Move
	before [][]Task
	from   int
	to     int
	err    error
}

type viewKeys struct {
	tui.Keys

	Left, Right       key.Binding
	Select            key.Binding
	MoveLeft, MoveRgt key.Binding
	MoveUp, MoveDown  key.Binding
	MoveTo            key.Binding
	More, Reload      key.Binding
}

func newViewKeys(env tui.Env) viewKeys {
	loc := env.Locale
	return viewKeys{
		Keys:  tui.NewKeys(loc),
		Left:  key.NewBinding(key.WithKeys("left", "h")),
		Right: key.NewBinding(key.WithKeys("right", "l")),
		// Select only shows the arrows in the help line.
		Select:   key.NewBinding(key.WithKeys("left", "right", "up", "down"), key.WithHelp("←↑↓→", loc.Get("select"))),
		MoveLeft: key.NewBinding(key.WithKeys("shift+left", "H"), key.WithHelp("H/L", loc.Get("move"))),
		MoveRgt:  key.NewBinding(key.WithKeys("shift+right", "L")),
		MoveUp:   key.NewBinding(key.WithKeys("shift+up", "K"), key.WithHelp("K/J", loc.Get("reorder"))),
		MoveDown: key.NewBinding(key.WithKeys("shift+down", "J")),
		MoveTo: key.NewBinding(
			key.WithKeys("1", "2", "3", "4", "5", "6", "7", "8", "9"),
			key.WithHelp("1-9", loc.Get("move to")),
		),
		More:   key.NewBinding(key.WithKeys("m"), key.WithHelp("m", loc.Get("more"))),
		Reload: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", loc.Get("reload"))),
	}
}

// load loads column i, again when it was loaded.
func (v *View) load(i int) tea.Cmd {
	c := &v.cols[i]
	c.seq++
	c.loading = true
	seq, id, limit := c.seq, c.ID, c.limit
	return func() tea.Msg {
		tasks, more, err := v.store.Load(v.ctx, id, limit)
		return loadedMsg{col: i, seq: seq, tasks: tasks, more: more, err: err}
	}
}

func (v *View) loaded(msg loadedMsg) {
	c := &v.cols[msg.col]
	if msg.seq != c.seq {
		return // a later load of the column is on its way
	}
	c.loading = false
	if msg.err != nil {
		v.notify(msg.err.Error(), true)
		return
	}
	// A copy: moves change it in place, never the store's array.
	c.tasks, c.more = slices.Clone(msg.tasks), msg.more
	c.row = min(c.row, max(len(c.tasks)-1, 0))
}

func (v *View) key(msg tea.KeyPressMsg) tea.Cmd {
	if v.ask != nil {
		return v.answer(msg)
	}
	if v.detail {
		if key.Matches(msg, v.keys.Quit) || key.Matches(msg, v.keys.Open) {
			v.detail = false
		}
		return nil
	}
	k := v.keys
	switch {
	case key.Matches(msg, k.Quit):
		return tea.Quit
	case key.Matches(msg, k.MoveLeft):
		return v.moveToColumn(v.col - 1)
	case key.Matches(msg, k.MoveRgt):
		return v.moveToColumn(v.col + 1)
	case key.Matches(msg, k.MoveUp):
		return v.reorder(-1)
	case key.Matches(msg, k.MoveDown):
		return v.reorder(1)
	case key.Matches(msg, k.MoveTo):
		return v.moveToColumn(int(msg.String()[0] - '1'))
	case key.Matches(msg, k.Left):
		v.col = max(v.col-1, 0)
	case key.Matches(msg, k.Right):
		v.col = min(v.col+1, len(v.cols)-1)
	case key.Matches(msg, k.Up):
		v.selectRow(-1)
	case key.Matches(msg, k.Down):
		v.selectRow(1)
	case key.Matches(msg, k.Top):
		v.selectRow(-len(v.cols[v.col].tasks))
	case key.Matches(msg, k.Bottom):
		v.selectRow(len(v.cols[v.col].tasks))
	case key.Matches(msg, k.Open):
		if _, row := v.Selected(); row >= 0 {
			v.detail = true
		}
	case key.Matches(msg, k.More):
		if c := &v.cols[v.col]; c.more {
			c.limit += PageSize
			return v.load(v.col)
		}
	case key.Matches(msg, k.Reload):
		v.message = ""
		return v.Init()
	}
	return nil
}

func (v *View) selectRow(delta int) {
	if len(v.cols) == 0 {
		return
	}
	c := &v.cols[v.col]
	c.row = min(max(c.row+delta, 0), max(len(c.tasks)-1, 0))
}

// moveToColumn moves the selected card to column to, on top for
// Completed, at the selected card's row otherwise.
func (v *View) moveToColumn(to int) tea.Cmd {
	_, row := v.Selected()
	if row < 0 || to < 0 || to >= len(v.cols) || to == v.col || v.busy {
		return nil
	}
	loc := v.env.Locale
	from := &v.cols[v.col]
	task := from.tasks[row]
	target := v.cols[to]
	if !CanMove(from.ID, target.ID, v.statuses, StatusColumn(task)) {
		v.notify(loc.Get("#%d can't go from %s to %s", task.Number, from.Name, target.Name), true)
		return nil
	}
	index := min(row, len(target.tasks))
	if target.ID == CompletedColumn {
		index = 0
	}
	m := Move{Task: task, From: from.ID, To: target.ID}
	if target.ID == CompletedColumn && OpenSubTasks(task) > 0 {
		v.ask = &m
		return nil
	}
	return v.apply(m, to, index)
}

// reorder moves the selected card up or down its column.
func (v *View) reorder(delta int) tea.Cmd {
	_, row := v.Selected()
	c := v.cols[v.col]
	if row < 0 || v.busy || c.ID == CompletedColumn {
		return nil
	}
	index := row + delta
	if index < 0 || index >= len(c.tasks) {
		return nil
	}
	return v.apply(Move{Task: c.tasks[row], From: c.ID, To: c.ID}, v.col, index)
}

// answer handles the question of a move to Completed of a task with open
// sub-tasks: y completes them too, n only the task, Esc keeps it.
func (v *View) answer(msg tea.KeyPressMsg) tea.Cmd {
	m := *v.ask
	switch msg.String() {
	case "y", "Y":
		m.WithSubTasks = true
	case "n", "N":
	case "esc", "q", "ctrl+c":
		v.ask = nil
		return nil
	default:
		return nil
	}
	v.ask = nil
	return v.apply(m, slices.IndexFunc(v.cols, func(c columnState) bool { return c.ID == CompletedColumn }), 0)
}

// apply shows a move at once, and saves it.
func (v *View) apply(m Move, to, index int) tea.Cmd {
	before := make([][]Task, len(v.cols))
	for i, c := range v.cols {
		before[i] = slices.Clone(c.tasks)
	}
	fromCol := v.col
	from := &v.cols[fromCol]
	from.tasks = slices.DeleteFunc(from.tasks, func(t Task) bool { return t.Id == m.Task.Id })
	target := &v.cols[to]
	index = min(index, len(target.tasks))
	moved := m.Task
	switch {
	case m.To == CompletedColumn:
		moved.CompletedAt = new(time.Now())
	case m.From == CompletedColumn:
		moved.CompletedAt = nil
	}
	if m.To != CompletedColumn && m.To != m.From || m.From == CompletedColumn {
		moved.Status = nil
		if id, err := uuid.Parse(m.To); err == nil {
			moved.Status = &id
		}
	}
	target.tasks = slices.Insert(target.tasks, index, moved)
	if index > 0 {
		m.After = new(target.tasks[index-1].Id)
	}
	from.row = min(from.row, max(len(from.tasks)-1, 0))
	v.col, target.row = to, index
	v.busy = true
	v.message = ""
	return func() tea.Msg {
		return movedMsg{move: m, before: before, from: fromCol, to: to, err: v.store.Move(v.ctx, m)}
	}
}

func (v *View) moved(msg movedMsg) tea.Cmd {
	v.busy = false
	if msg.err == nil {
		return nil
	}
	for i := range v.cols {
		v.cols[i].tasks = msg.before[i]
	}
	v.notify(v.env.Locale.Get("#%d not moved: %s", msg.move.Task.Number, msg.err.Error()), true)
	// The columns may have changed meanwhile: show them as they are.
	return tea.Batch(v.load(msg.from), v.load(msg.to))
}

func (v *View) notify(text string, failed bool) {
	v.message, v.failed = text, failed
}

// board draws the columns that fit the screen, the selected one among
// them.
func (v *View) board() string {
	if len(v.cols) == 0 {
		return v.env.Theme.Faint().Render(v.env.Locale.Get("No column."))
	}
	first, shown, colWidth := v.visibleColumns()
	rows := v.cardRows()
	parts := make([]string, 0, shown)
	for i := first; i < first+shown; i++ {
		parts = append(parts, lipgloss.NewStyle().Width(colWidth).MarginRight(1).Render(v.column(i, colWidth, rows)))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

// visibleColumns returns the columns that fit the screen, the selected
// one among them: the first, how many, and their width.
func (v *View) visibleColumns() (int, int, int) {
	width := v.width
	if width <= 0 {
		width = 80
	}
	shown := max(min(len(v.cols), width/(minColumnWidth+1)), 1)
	first := max(v.col-shown+1, 0)
	return first, shown, width/shown - 1
}

// cardRows is how many cards fit a column.
func (v *View) cardRows() int {
	if v.height <= 0 {
		return PageSize
	}
	// The title, the column's header, the more line and the footer.
	return max((v.height-4)/cardHeight, 1)
}

func (v *View) column(i, width, rows int) string {
	theme := v.env.Theme
	c := v.cols[i]
	header := fmt.Sprintf("%d %s (%d", i+1, c.Name, len(c.tasks))
	if c.more {
		header += "+"
	}
	header += ")"
	style := theme.Label()
	if i == v.col {
		style = theme.Heading().Underline(true)
	}
	var sb strings.Builder
	sb.WriteString(style.Render(ansi.Truncate(header, width, "…")))
	sb.WriteString("\n")
	if c.loading && len(c.tasks) == 0 {
		sb.WriteString(theme.Faint().Render(v.env.Locale.Get("loading…")))
		return sb.String()
	}
	first := max(c.row-rows+1, 0)
	last := min(first+rows, len(c.tasks))
	for j := first; j < last; j++ {
		sb.WriteString(v.card(c.tasks[j], width, i == v.col && j == c.row))
	}
	if last < len(c.tasks) || c.more {
		sb.WriteString(theme.Faint().Render(v.env.Locale.Get("more: m")))
	}
	return sb.String()
}

func (v *View) card(t Task, width int, selected bool) string {
	theme := v.env.Theme
	title := ansi.Truncate(fmt.Sprintf("#%d %s", t.Number, t.Name), width, "…")
	info := ansi.Truncate(strings.Join(v.cardInfo(t), " · "), width, "…")
	if selected {
		accent := lipgloss.NewStyle().Foreground(theme.Accent).Bold(true).Reverse(true)
		return accent.Render(fmt.Sprintf("%-*s", width, title)) + "\n" + theme.Faint().Render(info) + "\n"
	}
	return title + "\n" + theme.Faint().Render(info) + "\n"
}

// cardInfo is the second line of a card: assignee, due date, sub-tasks,
// labels.
func (v *View) cardInfo(t Task) []string {
	var info []string
	if t.Assignee != nil {
		info = append(info, v.person(*t.Assignee))
	}
	if t.DueDate != nil {
		info = append(info, i18n.Day(v.env.Locale, t.DueDate.Local()))
	}
	if n := deref(t.SubTasksCount); n > 0 {
		info = append(info, fmt.Sprintf("%d/%d", deref(t.SubTasksDoneCount), n))
	}
	for _, l := range t.Labels {
		info = append(info, LabelName(l))
	}
	if len(info) == 0 {
		info = append(info, "-")
	}
	return info
}

// details draws the selected card.
func (v *View) details() string {
	loc := v.env.Locale
	id, row := v.Selected()
	if row < 0 {
		return ""
	}
	c := v.cols[slices.IndexFunc(v.cols, func(c columnState) bool { return c.ID == id })]
	t := c.tasks[row]
	fields := []tui.Field{
		{Label: loc.Get("Column"), Value: c.Name},
		{Label: loc.Get("Assignee"), Value: v.assignee(t)},
		{Label: loc.Get("Due"), Value: day(loc, t.DueDate)},
		{Label: loc.Get("Sub-tasks"), Value: fmt.Sprintf("%d/%d", deref(t.SubTasksDoneCount), deref(t.SubTasksCount))},
		{Label: loc.Get("Comments"), Value: strconv.FormatInt(t.CommentsCount, 10)},
		{Label: loc.Get("Created"), Value: i18n.Day(loc, t.CreatedAt.Local())},
	}
	if t.Sprint != nil {
		fields = append(fields, tui.Field{Label: loc.Get("Sprint"), Value: strconv.FormatInt(*t.Sprint, 10)})
	}
	if len(t.Labels) > 0 {
		names := make([]string, len(t.Labels))
		for i, l := range t.Labels {
			names[i] = LabelName(l)
		}
		fields = append(fields, tui.Field{Label: loc.Get("Labels"), Value: strings.Join(names, ", ")})
	}
	return tui.Card(v.env.Theme, fmt.Sprintf("#%d %s", t.Number, t.Name), fields, "")
}

func (v *View) footer() string {
	loc := v.env.Locale
	var line string
	switch {
	case v.ask != nil:
		line = v.env.Theme.Heading().Render(loc.GetN(
			"#%d has %d open sub-task: complete it too? y/n, esc cancels",
			"#%d has %d open sub-tasks: complete them too? y/n, esc cancels",
			int(OpenSubTasks(v.ask.Task)), v.ask.Task.Number, OpenSubTasks(v.ask.Task),
		))
	case v.detail:
		line = v.help.ShortHelpView([]key.Binding{v.keys.Back})
	default:
		k := v.keys
		line = v.help.ShortHelpView([]key.Binding{
			k.Quit, k.Select, k.MoveLeft, k.MoveUp, k.MoveTo, k.Open, k.More, k.Reload,
		})
		if v.message != "" {
			style := v.env.Theme.Faint()
			if v.failed {
				style = v.env.Theme.Bad()
			}
			line = style.Render(v.message) + "\n" + line
		}
	}
	if v.width > 0 {
		lines := strings.Split(line, "\n")
		for i, l := range lines {
			lines[i] = ansi.Truncate(l, v.width, "…")
		}
		line = strings.Join(lines, "\n")
	}
	return line
}

func (v *View) assignee(t Task) string {
	if t.Assignee == nil {
		return "-"
	}
	return v.person(*t.Assignee)
}

func (v *View) person(id uuid.UUID) string {
	if name := v.opts.People[id]; name != "" {
		return name
	}
	return id.String()[:8]
}

func day(loc i18n.Locale, t *time.Time) string {
	if t == nil {
		return "-"
	}
	return i18n.Day(loc, t.Local())
}
