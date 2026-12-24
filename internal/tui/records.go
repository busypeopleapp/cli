package tui

import (
	"context"
	"errors"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// Records is a full-screen list of items changed from it: a Table whose
// keys hand the terminal to an action, then read the list again and say
// what was done.
type Records[T any] struct {
	Title   string
	Columns []string
	// Row is the cells of item.
	Row func(item T) []string
	// List reads the items again, after an action.
	List func(ctx context.Context) ([]T, error)
	// Open is what Enter does on an item, when no action takes that key.
	Open    func(item T) tea.Cmd
	Actions []RecordAction[T]
}

// RecordAction is a key acting on the selected item of Records.
type RecordAction[T any] struct {
	// Key is the key, "enter" included, and Help what the help line says
	// it does.
	Key, Help string
	// Run acts on item, with the terminal to run forms and views on, and
	// returns what it did, shown under the list; ErrAborted for nothing.
	Run func(ctx context.Context, env Env, item T) (string, error)
	// Enabled, when set, tells whether it applies to item.
	Enabled func(item T) bool
	// Always runs it when no item is shown too, on a zero one: a key about
	// the whole list.
	Always bool
}

// Show opens the list on items until the user leaves it.
func (r Records[T]) Show(ctx context.Context, env Env, items []T) error {
	v := &recordsView[T]{ctx: ctx, env: env, records: r, items: items}
	v.table = NewTable(env, r.Columns, v.rows()).Title(r.Title)
	enter := false
	for _, a := range r.Actions {
		if a.Key == enterKey {
			enter = true
			v.table.OnOpen(func(row int) tea.Cmd { return v.act(row, a) }).OpenHelp(a.Help)
			continue
		}
		v.table.Actions(Action{
			Key:    key.NewBinding(key.WithKeys(a.Key), key.WithHelp(a.Key, a.Help)),
			Run:    func(row int) tea.Cmd { return v.act(row, a) },
			Always: a.Always,
			Enabled: func(row int) bool {
				return row < 0 || a.Enabled == nil || a.Enabled(v.items[row])
			},
		})
	}
	switch {
	case enter:
	case r.Open != nil:
		v.table.OnOpen(func(row int) tea.Cmd { return r.Open(v.items[row]) })
	default:
		v.table.NoOpen()
	}
	if _, err := env.Run(ctx, v); err != nil && !errors.Is(err, ErrAborted) {
		return err
	}
	return nil
}

// recordsView is the model of Records.
type recordsView[T any] struct {
	ctx     context.Context //nolint:containedctx // The view's commands call the API.
	env     Env
	records Records[T]
	items   []T
	table   *Table
}

// recordsMsg is what an action did, and the items read again after it.
type recordsMsg[T any] struct {
	items  []T
	read   bool
	status string
	err    error
}

// Init starts nothing.
func (*recordsView[T]) Init() tea.Cmd {
	return nil
}

// Update says what an action did, and hands the rest to the table.
func (v *recordsView[T]) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	done, ok := msg.(recordsMsg[T])
	if !ok {
		_, cmd := v.table.Update(msg)
		return v, cmd
	}
	if done.read {
		v.items = done.items
		v.table.SetRows(v.rows())
	}
	switch {
	case errors.Is(done.err, ErrAborted):
	case done.err != nil:
		v.table.Update(StatusMsg{Text: done.err.Error(), Level: StatusBad})
	default:
		v.table.Update(StatusMsg{Text: done.status, Level: StatusGood})
	}
	return v, nil
}

// View draws the table.
func (v *recordsView[T]) View() tea.View {
	return v.table.View()
}

func (v *recordsView[T]) rows() [][]string {
	rows := make([][]string, len(v.items))
	for i, item := range v.items {
		rows[i] = v.records.Row(item)
	}
	return rows
}

// act runs a on the item of row, then reads the list again.
func (v *recordsView[T]) act(row int, a RecordAction[T]) tea.Cmd {
	var item T
	if row >= 0 {
		item = v.items[row]
	}
	var msg recordsMsg[T]
	return Exec(v.ctx, v.env, func(ctx context.Context, env Env) error {
		var err error
		if msg.status, err = a.Run(ctx, env, item); err != nil {
			return err
		}
		if msg.items, err = v.records.List(ctx); err != nil {
			return err
		}
		msg.read = true
		return nil
	}, func(err error) tea.Msg {
		msg.err = err
		return msg
	})
}
