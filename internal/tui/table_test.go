package tui_test

import (
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

var tasks = [][]string{
	{"#12", "Write the notes", "In progress"},
	{"#3", "Plan the sprint", "Done"},
	{"#120", "Fix the login", "To do"},
}

func TestOpenKey(t *testing.T) {
	t.Parallel()
	opened, off := 0, 0
	open := func(int) tea.Cmd { opened++; return nil }
	table := newTable(t).OnOpen(open)
	assert.Contains(t, view(table), "enter/o open")
	send(table, "o", "enter")
	assert.Equal(t, 2, opened)
	send(table, "/", "o", "enter")
	assert.Equal(t, 2, opened, "typed in the filter")

	table = newTable(t).OnOpen(open).Actions(tui.Action{
		Key: key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "off")),
		Run: func(int) tea.Cmd { off++; return nil },
	})
	assert.NotContains(t, view(table), "enter/o")
	send(table, "o")
	assert.Equal(t, []int{2, 1}, []int{opened, off}, "the action has it")

	table = newTable(t).OnOpen(open).OpenHelp("change")
	send(table, "o")
	assert.Equal(t, 2, opened, "Enter does something else than open")
	table = newTable(t)
	send(table, "o")
	_, chosen := table.Chosen()
	assert.False(t, chosen, "o picks nothing")
}

func newTable(t *testing.T) *tui.Table {
	t.Helper()
	return tui.NewTable(testhelpers.TUIEnv(t), []string{"ID", "NAME", "STATUS"}, tasks).Title("Tasks")
}

// press returns the message of a key: enter, esc, down, or one character.
func press(text string) tea.KeyPressMsg {
	switch text {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "ctrl+o":
		return tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}
	default:
		return tea.KeyPressMsg{Code: []rune(text)[0], Text: text}
	}
}

// send gives a model keys one after the other, outside a program.
func send(m tea.Model, keys ...string) {
	for _, k := range keys {
		m.Update(press(k))
	}
}

func view(m tea.Model) string {
	return ansi.Strip(m.View().Content)
}

func finish(t *testing.T, tm *teatest.TestModel) tea.Model {
	t.Helper()
	return tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second))
}

func TestTablePick(t *testing.T) {
	t.Parallel()
	tm := teatest.NewTestModel(t, newTable(t), teatest.WithInitialTermSize(80, 24))
	tm.Send(press("down"))
	tm.Send(press("enter"))
	table, ok := finish(t, tm).(*tui.Table)
	require.True(t, ok)
	row, ok := table.Chosen()
	require.True(t, ok)
	assert.Equal(t, 1, row)
}

func TestTableQuit(t *testing.T) {
	t.Parallel()
	tm := teatest.NewTestModel(t, newTable(t), teatest.WithInitialTermSize(80, 24))
	tm.Send(press("q"))
	table, ok := finish(t, tm).(*tui.Table)
	require.True(t, ok)
	_, ok = table.Chosen()
	assert.False(t, ok)
}

func TestTableView(t *testing.T) {
	t.Parallel()
	table := newTable(t)
	got := view(table)
	assert.Contains(t, got, "Tasks\n")
	assert.Contains(t, got, "Write the notes")
	assert.Contains(t, got, "3 of 3")
	assert.Contains(t, got, "/ filter")
	assert.True(t, table.View().AltScreen)
}

func TestTableSort(t *testing.T) {
	t.Parallel()
	table := newTable(t)
	send(table, "s") // by ID, as numbers: #3, #12, #120
	assert.Equal(t, []int{1, 0, 2}, table.Visible())
	assert.Contains(t, view(table), "ID ↑")
	send(table, "r")
	assert.Equal(t, []int{2, 0, 1}, table.Visible())
	assert.Contains(t, view(table), "ID ↓")
	send(table, "s") // by name
	assert.Equal(t, []int{0, 1, 2}, table.Visible(), "names, descending")
	send(table, "s", "s") // by status, then the server's order
	assert.Equal(t, []int{0, 1, 2}, table.Visible())
	assert.NotContains(t, view(table), "STATUS ↑")
}

func TestTableSortDates(t *testing.T) {
	t.Parallel()
	table := tui.NewTable(testhelpers.TUIEnv(t), []string{"WHEN"}, [][]string{
		{"Jan 5, 2027 9:00 AM"}, {"Apr 1, 2026"}, {""}, {"Dec 31, 2026 10:00 AM–11:00 AM"}, {"Dec 31, 2026 9:00 AM"},
	})
	send(table, "s") // by when they are, not by the letters of their months
	assert.Equal(t, []int{2, 1, 4, 3, 0}, table.Visible())
	send(table, "r")
	assert.Equal(t, []int{0, 3, 4, 1, 2}, table.Visible())
}

func TestTableFilter(t *testing.T) {
	t.Parallel()
	table := newTable(t)
	send(table, "down", "/", "d", "o") // Done, To do
	assert.Equal(t, []int{1, 2}, table.Visible())
	assert.Contains(t, view(table), "2 of 3")
	row, ok := table.Selected()
	require.True(t, ok)
	assert.Equal(t, 1, row, "the selected row stays selected")
	send(table, "enter") // ends the filter's input, keeps the filter
	assert.Equal(t, []int{1, 2}, table.Visible())
	send(table, "esc") // clears the filter
	assert.Equal(t, []int{0, 1, 2}, table.Visible())
	send(table, "/", "z", "z", "z")
	assert.Empty(t, table.Visible())
	_, ok = table.Selected()
	assert.False(t, ok)
}

func TestTableActionsAndRows(t *testing.T) {
	t.Parallel()
	var done, printed []int
	table := tui.NewTable(testhelpers.TUIEnv(t), []string{"ID", "NAME", "STATUS"}, tasks[:1]).Loading().
		Actions(tui.Action{
			Key: key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "done")),
			Run: func(row int) tea.Cmd {
				done = append(done, row)
				return nil
			},
		}).
		OnPreview(func(row int) tea.Cmd {
			printed = append(printed, row)
			return nil
		}).
		OnOpen(func(int) tea.Cmd { return tea.Quit })
	table.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	assert.Contains(t, view(table), "loading…")
	assert.Contains(t, view(table), "x done")
	assert.Contains(t, view(table), "enter/o markdown")
	assert.Contains(t, view(table), "ctrl+o preview")
	tm := teatest.NewTestModel(t, table, teatest.WithInitialTermSize(80, 24))
	tm.Send(tui.RowsMsg{Rows: tasks[1:], Done: true})
	tm.Send(press("down"))
	tm.Send(press("x"))
	tm.Send(press("ctrl+o"))
	tm.Send(press("enter"))
	final, ok := finish(t, tm).(*tui.Table)
	require.True(t, ok)
	assert.Equal(t, []int{1}, done)
	assert.Equal(t, []int{1}, printed)
	assert.NotContains(t, view(final), "loading…")
	assert.Contains(t, view(final), "Fix the login")
	_, ok = final.Chosen()
	assert.False(t, ok, "OnOpen opens, it doesn't pick")
}

func TestTableNarrow(t *testing.T) {
	t.Parallel()
	table := newTable(t)
	table.Update(tea.WindowSizeMsg{Width: 30, Height: 10})
	for line := range splitLines(view(table)) {
		assert.LessOrEqual(t, ansi.StringWidth(line), 30, line)
	}
}

func TestTableAlwaysActionAndSelect(t *testing.T) {
	t.Parallel()
	var runs []int
	action := func(always bool) tui.Action {
		return tui.Action{
			Key: key.NewBinding(key.WithKeys("backspace"), key.WithHelp("⌫", "up")),
			Run: func(row int) tea.Cmd {
				runs = append(runs, row)
				return nil
			},
			Always: always,
		}
	}
	empty := tui.NewTable(testhelpers.TUIEnv(t), []string{"ID"}, nil).Actions(action(false))
	empty.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	assert.Empty(t, runs, "no row, no action")
	empty = tui.NewTable(testhelpers.TUIEnv(t), []string{"ID"}, nil).Actions(action(true))
	empty.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	assert.Equal(t, []int{-1}, runs, "Always runs without a row")

	table := newTable(t).Actions(action(true))
	table.Select(2)
	table.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	assert.Equal(t, []int{-1, 2}, runs)
	send(table, "s") // Sorted by ID: #12, #120, #3.
	row, ok := table.Selected()
	require.True(t, ok)
	assert.Equal(t, 2, row, "the row stays selected")
}

func TestTableActionTakesSortKey(t *testing.T) {
	t.Parallel()
	var renamed []int
	table := newTable(t).Actions(tui.Action{
		Key: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename")),
		Run: func(row int) tea.Cmd {
			renamed = append(renamed, row)
			return nil
		},
	})
	table.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	send(table, "s") // Sorted: r would reverse the order, it renames instead.
	table.Select(1)
	send(table, "r")
	assert.Equal(t, []int{1}, renamed)
	assert.Contains(t, view(table), "r rename")
	assert.NotContains(t, view(table), "r reverse")
	assert.Contains(t, view(table), "s sort", "the other sort key stays")
}

func TestTableActionEnabled(t *testing.T) {
	t.Parallel()
	var renamed []int
	table := newTable(t).Actions(tui.Action{
		Key:     key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "rename")),
		Run:     func(row int) tea.Cmd { renamed = append(renamed, row); return nil },
		Enabled: func(row int) bool { return row == 1 },
	})
	table.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	send(table, "x")
	assert.Empty(t, renamed, "not on the first row")
	assert.NotContains(t, view(table), "x rename")
	table.Select(1)
	send(table, "x")
	assert.Equal(t, []int{1}, renamed)
	assert.Contains(t, view(table), "x rename")
}

func TestTableNoOpen(t *testing.T) {
	t.Parallel()
	table := newTable(t).NoOpen()
	table.Update(tea.WindowSizeMsg{Width: 120, Height: 24})
	assert.NotContains(t, view(table), "enter")
	_, cmd := table.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, cmd, "enter does nothing")
	_, chosen := table.Chosen()
	assert.False(t, chosen)
}
