package tui

import (
	"context"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// FinderDelay is how long the Finder waits after the last key before it
// searches.
const FinderDelay = 250 * time.Millisecond

// FinderItem is a result of a Finder: its group (Tasks, Pages...), what
// it shows, and what Enter does on it.
type FinderItem struct {
	// ID is what Refresh finds the selected item by; the other fields of an
	// item without one don't tell it from another.
	ID     string
	Group  string
	Title  string
	Detail string
	// Open is what Enter does on the item; nil opens nothing.
	Open func() tea.Cmd
	// Preview is what ctrl+o does on an item whose page Open opens as
	// Markdown: open it as a preview, its pictures drawn; nil does nothing.
	Preview func() tea.Cmd
}

// Finder is a full-screen search as you type: a query line, and under it
// the results, grouped, that search gives for the query once typing
// pauses (FinderDelay). The arrows move among the results, Enter opens
// one, ctrl+o opens it as a preview (FinderItem.Preview), Esc quits.
//
// NewFilter gives one over a list held in memory, filtered at each key.
type Finder struct {
	ctx     context.Context //nolint:containedctx // The searches it starts need it.
	env     Env
	title   string
	search  func(ctx context.Context, query string) ([]FinderItem, error)
	filter  *Filter // Of a list held in memory; search is then nil.
	input   textinput.Model
	help    help.Model
	keys    finderKeys
	items   []FinderItem
	cursor  int
	offset  int
	seq     int
	status  StatusMsg
	loading bool
	width   int
	height  int
}

// finderTickMsg is the pause after the key that made query seq.
type finderTickMsg struct{ seq int }

// finderResultsMsg is what the search of query seq found.
type finderResultsMsg struct {
	seq   int
	items []FinderItem
	err   error
}

// Filter is the list held in memory of a NewFilter, and what is told of it.
type Filter struct {
	// Items returns the results for a query, all of them for an empty one.
	// It runs at each key: it must be quick.
	Items func(query string) []FinderItem
	// Placeholder shows in the empty query.
	Placeholder string
	// Header, when set, is what shows between the query and the results, on
	// a line or more: filters, and the keys that change them (Actions).
	Header func(width int) string
	// Count says how many results there are.
	Count func(n int) string
	// Empty shows in place of the results when there is none.
	Empty func() string
	// Actions act on keys, before the query gets them: Run gets the index of
	// the selected result. Letters must be left to the query. The results
	// are then read again (Refresh).
	Actions []Action
	// Load, when set, runs when the view opens.
	Load tea.Cmd
}

// RefreshMsg has a NewFilter read its results again (see Finder.Refresh),
// after Apply, which changes what they come from: the end of a Load, or of a
// form an action opened.
type RefreshMsg struct {
	Apply func()
}

// finderKeys are the keys of a Finder: letters go to the query.
type finderKeys struct {
	Up, Down, PageUp, PageDown, Open, Markdown, Preview, Quit key.Binding
}

// NewFinder returns a Finder whose searches call search, with ctx.
func NewFinder(
	ctx context.Context,
	env Env,
	title string,
	search func(ctx context.Context, query string) ([]FinderItem, error),
) *Finder {
	loc := env.Locale
	f := &Finder{
		ctx: ctx, env: env, title: title, search: search, help: help.New(),
		width: env.Width, height: env.Height,
		keys: finderKeys{
			Up:       key.NewBinding(key.WithKeys("up", "ctrl+p"), key.WithHelp("↑", loc.Get("up"))),
			Down:     key.NewBinding(key.WithKeys("down", "ctrl+n"), key.WithHelp("↓", loc.Get("down"))),
			PageUp:   key.NewBinding(key.WithKeys("pgup")),
			PageDown: key.NewBinding(key.WithKeys("pgdown")),
			Open:     key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", loc.Get("open"))),
			Markdown: key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", loc.Get("markdown"))),
			Preview:  key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", loc.Get("preview"))),
			Quit:     key.NewBinding(key.WithKeys("esc", "ctrl+c"), key.WithHelp("esc", loc.Get("quit"))),
		},
	}
	f.help.Styles.ShortKey = env.Theme.Heading()
	f.help.Styles.ShortDesc = env.Theme.Faint()
	f.help.Styles.ShortSeparator = env.Theme.Faint()
	f.input = textinput.New()
	f.input.Prompt = "› "
	f.input.Placeholder = loc.Get("type to search")
	f.input.Focus()
	return f
}

// NewFilter returns a Finder over a list held in memory: every result shows
// without a query, and each key filters them at once.
func NewFilter(env Env, title string, filter Filter) *Finder {
	f := NewFinder(context.Background(), env, title, nil)
	f.filter = &filter
	f.input.Placeholder = filter.Placeholder
	f.Refresh()
	return f
}

// Refresh reads the results of a NewFilter again, when what they come from
// changed: the item selected stays so (FinderItem.ID) while it is still there,
// but the first one, whose place at the top stays.
func (f *Finder) Refresh() {
	if f.filter == nil {
		return
	}
	selected := ""
	if i, ok := f.Selected(); ok {
		selected = f.items[i].ID
	}
	f.items = f.filter.Items(strings.TrimSpace(f.input.Value()))
	at := slices.IndexFunc(f.items, func(item FinderItem) bool { return selected != "" && item.ID == selected })
	switch {
	case f.cursor == 0:
		at = 0 // Not moved yet: the list stays at its top.
	case at < 0:
		at = max(min(f.cursor, len(f.items)-1), 0)
	}
	f.cursor = at
	f.scroll()
}

// Query sets the query the Finder starts with, searched at once.
func (f *Finder) Query(query string) *Finder {
	f.input.SetValue(query)
	f.input.CursorEnd()
	f.Refresh()
	return f
}

// Items returns the results shown.
func (f *Finder) Items() []FinderItem {
	return f.items
}

// Selected returns the index of the result selected; ok is false when
// there is none.
func (f *Finder) Selected() (int, bool) {
	return f.cursor, f.cursor < len(f.items)
}

// Init searches the query it starts with, if any.
func (f *Finder) Init() tea.Cmd {
	if f.filter != nil {
		return f.filter.Load
	}
	if strings.TrimSpace(f.input.Value()) == "" {
		return nil
	}
	return f.find(f.seq)
}

// Update handles keys, pauses, results and resizes.
func (f *Finder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		f.width, f.height = msg.Width, msg.Height
		f.scroll()
		return f, nil
	case RefreshMsg:
		if msg.Apply != nil {
			msg.Apply()
		}
		f.Refresh()
		return f, nil
	case StatusMsg:
		f.status = msg
		return f, nil
	case finderTickMsg:
		if msg.seq != f.seq || strings.TrimSpace(f.input.Value()) == "" {
			return f, nil
		}
		return f, f.find(msg.seq)
	case finderResultsMsg:
		if msg.seq != f.seq {
			return f, nil // A later query is coming.
		}
		f.loading = false
		if msg.err != nil {
			f.status = StatusMsg{Text: msg.err.Error(), Level: StatusBad}
			return f, nil
		}
		f.items, f.cursor, f.offset = msg.items, 0, 0
		return f, nil
	case tea.KeyPressMsg:
		return f, f.updateKey(msg)
	}
	var cmd tea.Cmd
	before := f.input.Value()
	f.input, cmd = f.input.Update(msg) // A text pasted, too.
	return f, tea.Batch(cmd, f.typed(before))
}

// View draws the title, the query, the results and the help line, on
// the whole screen.
func (f *Finder) View() tea.View {
	var sb strings.Builder
	if f.title != "" {
		sb.WriteString(f.env.Theme.Heading().Render(f.title))
		sb.WriteString("\n")
	}
	sb.WriteString(f.input.View())
	sb.WriteString("\n")
	if header := f.header(); header != "" {
		for line := range strings.SplitSeq(header, "\n") {
			sb.WriteString(f.fit(line))
			sb.WriteString("\n")
		}
	}
	sb.WriteString("\n")
	lines, _ := f.lines()
	if len(lines) == 0 && f.filter != nil && f.filter.Empty != nil {
		lines = strings.Split(f.filter.Empty(), "\n")
	}
	end := len(lines)
	if rows := f.rows(); rows > 0 {
		end = min(end, f.offset+rows)
	}
	for _, line := range lines[min(f.offset, len(lines)):end] {
		sb.WriteString(f.fit(line))
		sb.WriteString("\n")
	}
	sb.WriteString(f.fit(f.footer()))
	v := tea.NewView(sb.String())
	v.AltScreen = true
	return v
}

func (f *Finder) updateKey(msg tea.KeyPressMsg) tea.Cmd {
	f.status = StatusMsg{}
	switch {
	case key.Matches(msg, f.keys.Quit):
		return tea.Quit
	case key.Matches(msg, f.keys.Up):
		if f.cursor > 0 {
			f.cursor--
			f.scroll()
		}
		return nil
	case key.Matches(msg, f.keys.Down):
		if f.cursor < len(f.items)-1 {
			f.cursor++
			f.scroll()
		}
		return nil
	case key.Matches(msg, f.keys.PageUp):
		f.cursor = max(f.cursor-max(f.rows(), 1), 0)
		f.scroll()
		return nil
	case key.Matches(msg, f.keys.PageDown):
		f.cursor = max(min(f.cursor+max(f.rows(), 1), len(f.items)-1), 0)
		f.scroll()
		return nil
	case key.Matches(msg, f.keys.Open):
		if i, ok := f.Selected(); ok && f.items[i].Open != nil {
			return f.items[i].Open()
		}
		return nil
	case key.Matches(msg, f.keys.Preview):
		if i, ok := f.Selected(); ok && f.items[i].Preview != nil {
			return f.items[i].Preview()
		}
		return nil
	}
	if a, ok := f.action(msg); ok {
		row, selected := f.Selected()
		if !selected {
			row = -1
		}
		if !selected && !a.Always || a.Enabled != nil && !a.Enabled(row) {
			return nil
		}
		cmd := a.Run(row)
		f.Refresh()
		return cmd
	}
	before := f.input.Value()
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	return tea.Batch(cmd, f.typed(before))
}

// action is the action of a NewFilter on a key.
func (f *Finder) action(msg tea.KeyPressMsg) (Action, bool) {
	if f.filter == nil {
		return Action{}, false
	}
	i := slices.IndexFunc(f.filter.Actions, func(a Action) bool { return key.Matches(msg, a.Key) })
	if i < 0 {
		return Action{}, false
	}
	return f.filter.Actions[i], true
}

// typed searches what the query became, when it is no longer before: at once
// in a list held in memory, once typing pauses otherwise.
func (f *Finder) typed(before string) tea.Cmd {
	query := strings.TrimSpace(f.input.Value())
	switch {
	case f.input.Value() == before:
		return nil
	case f.filter != nil:
		f.items, f.cursor, f.offset = f.filter.Items(query), 0, 0
		return nil
	}
	f.seq++
	if query == "" {
		f.items, f.cursor, f.offset, f.loading = nil, 0, 0, false
		return nil
	}
	seq := f.seq
	return tea.Tick(FinderDelay, func(time.Time) tea.Msg { return finderTickMsg{seq: seq} })
}

// header is what a NewFilter shows under the query.
func (f *Finder) header() string {
	if f.filter == nil || f.filter.Header == nil {
		return ""
	}
	return f.filter.Header(f.width)
}

// find searches the query of seq.
func (f *Finder) find(seq int) tea.Cmd {
	f.loading = true
	query := strings.TrimSpace(f.input.Value())
	return func() tea.Msg {
		items, err := f.search(f.ctx, query)
		return finderResultsMsg{seq: seq, items: items, err: err}
	}
}

// lines are the results drawn, group titles included, and the line of
// each item.
func (f *Finder) lines() ([]string, []int) {
	theme := f.env.Theme
	var lines []string
	at := make([]int, len(f.items))
	group := ""
	for i, item := range f.items {
		if item.Group != group {
			if i > 0 {
				lines = append(lines, "")
			}
			group = item.Group
			lines = append(lines, theme.Heading().Render(group))
		}
		title := "  " + item.Title
		if i == f.cursor {
			title = theme.Heading().Reverse(true).Render("› " + item.Title)
		}
		if item.Detail != "" {
			title += "  " + theme.Faint().Render(item.Detail)
		}
		at[i] = len(lines)
		lines = append(lines, title)
	}
	return lines, at
}

// rows is how many lines of results fit; 0 when the height is unknown.
func (f *Finder) rows() int {
	if f.height <= 0 {
		return 0
	}
	chrome := 4 // query, blank line, footer, and the line under it
	if f.title != "" {
		chrome++
	}
	if header := f.header(); header != "" {
		chrome += strings.Count(header, "\n") + 1
	}
	return max(f.height-chrome, 1)
}

// scroll keeps the selected result on screen.
func (f *Finder) scroll() {
	rows := f.rows()
	if rows == 0 || len(f.items) == 0 {
		return
	}
	_, at := f.lines()
	line := at[f.cursor]
	if f.cursor == 0 {
		line = 0 // its group title too
	}
	switch {
	case line < f.offset:
		f.offset = line
	case line >= f.offset+rows:
		f.offset = line - rows + 1
	}
}

func (f *Finder) footer() string {
	status := f.env.Theme.Faint().Render(f.count())
	if f.status.Text != "" {
		status = statusStyle(f.env.Theme, f.status.Level).Render(f.status.Text)
	}
	bindings := []key.Binding{f.keys.Quit, f.keys.Up, f.keys.Down, f.keys.Open}
	if i, ok := f.Selected(); ok && f.items[i].Preview != nil {
		bindings = []key.Binding{f.keys.Quit, f.keys.Up, f.keys.Down, f.keys.Markdown, f.keys.Preview}
	}
	return status + "  " + f.help.ShortHelpView(bindings)
}

// count says how many results there are, or that a search runs.
func (f *Finder) count() string {
	loc := f.env.Locale
	switch {
	case f.filter != nil && f.filter.Count != nil:
		return f.filter.Count(len(f.items))
	case f.loading:
		return loc.Get("searching…")
	case strings.TrimSpace(f.input.Value()) == "":
		return loc.Get("type to search")
	case len(f.items) == 0:
		return loc.Get("no result")
	}
	return loc.GetN("%d result", "%d results", len(f.items), len(f.items))
}

func (f *Finder) fit(line string) string {
	if f.width > 0 {
		return ansi.Truncate(line, f.width, "…")
	}
	return line
}
