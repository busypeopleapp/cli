package reminders

import (
	"context"
	"errors"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// viewStates are the states the view shows without --state.
var viewStates = []string{
	string(api.DocumentsRemindersGetParamsStateOverdue),
	string(api.DocumentsRemindersGetParamsStateUpcoming),
}

// view is the interactive list of the user's reminders: a table whose
// keys pick the states shown, mark a reminder done and turn it off, and
// whose Enter opens a reminder's page.
type view struct {
	ctx    context.Context //nolint:containedctx // A Bubble Tea model's commands need it.
	st     *app.State
	o      *opened
	env    tui.Env
	opts   paging.Options
	picked []string
	items  []api.DocumentsReminderOutput
	table  *tui.Table
}

// loadedMsg is the list read again, after a change or a new choice of
// states, and what to say about the change.
type loadedMsg struct {
	picked []string
	items  []api.DocumentsReminderOutput
	status tui.StatusMsg
	err    error
}

// pickedMsg is the states chosen with f.
type pickedMsg struct {
	picked []string
	err    error
}

func (o *opened) view(ctx context.Context, st *app.State, env tui.Env, opts paging.Options, picked []string) error {
	items, err := o.fetchStates(ctx, st, opts, picked)
	if err != nil {
		return err
	}
	v := &view{ctx: ctx, st: st, o: o, env: env, opts: opts, picked: picked, items: items}
	loc := st.Locale
	v.table = tui.NewTable(env, []string{loc.Get("WHEN"), loc.Get("WHAT"), loc.Get("FROM"), loc.Get("STATE")},
		v.rows()).Title(v.title()).OnOpen(v.open).OnPreview(v.print).Actions(
		tui.Action{Key: key.NewBinding(key.WithKeys("f"), key.WithHelp("f", loc.Get("states"))), Run: v.pick},
		tui.Action{Key: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", loc.Get("done"))), Run: v.done},
		tui.Action{Key: key.NewBinding(key.WithKeys("o"), key.WithHelp("o", loc.Get("off"))), Run: v.off},
	)
	_, err = env.Run(ctx, v)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

func (v *view) Init() tea.Cmd {
	return nil
}

func (v *view) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loadedMsg:
		if msg.err != nil {
			v.table.Update(tui.StatusMsg{Text: msg.err.Error(), Level: tui.StatusBad})
			return v, nil
		}
		v.picked, v.items = msg.picked, msg.items
		v.table.Title(v.title())
		v.table.SetRows(v.rows())
		if msg.status.Text != "" {
			v.table.Update(msg.status)
		}
		return v, nil
	case pickedMsg:
		if msg.err != nil {
			return v, nil // Aborted: the states stay.
		}
		return v, v.load(msg.picked, tui.StatusMsg{})
	}
	_, cmd := v.table.Update(msg)
	return v, cmd
}

func (v *view) View() tea.View {
	return v.table.View()
}

// rows are the table's rows, one per item.
func (v *view) rows() [][]string {
	now := time.Now()
	rows := make([][]string, len(v.items))
	for i, r := range v.items {
		rows[i] = []string{due(v.st.Locale, r), what(v.st, r), source(v.st, r), stateOf(v.st, r, now)}
	}
	return rows
}

// title names the states shown.
func (v *view) title() string {
	names := make([]string, len(v.picked))
	for i, s := range v.picked {
		names[i] = stateName(v.st, s)
	}
	if len(names) == 0 {
		return v.st.Locale.Get("Reminders")
	}
	return v.st.Locale.Get("Reminders: %s", strings.Join(names, ", "))
}

// stateName is how a state is named in the view.
func stateName(st *app.State, s string) string {
	loc := st.Locale
	switch api.DocumentsRemindersGetParamsState(s) {
	case api.DocumentsRemindersGetParamsStateOverdue:
		return loc.Get("overdue")
	case api.DocumentsRemindersGetParamsStateUpcoming:
		return loc.Get("upcoming")
	case api.DocumentsRemindersGetParamsStateDone:
		return loc.Get("done")
	case api.DocumentsRemindersGetParamsStateSent:
		return loc.Get("sent")
	case api.DocumentsRemindersGetParamsStateDisabled:
		return loc.Get("off")
	}
	return s
}

// load reads the list of the states picked again, then says status.
func (v *view) load(picked []string, status tui.StatusMsg) tea.Cmd {
	return func() tea.Msg {
		items, err := v.o.fetchStates(v.ctx, v.st, v.opts, picked)
		return loadedMsg{picked: picked, items: items, status: status, err: err}
	}
}

// pick asks for the states to show.
func (v *view) pick(int) tea.Cmd {
	options := make([]tui.Option[string], len(states))
	for i, s := range states {
		options[i] = tui.Option[string]{Label: stateName(v.st, s), Value: s}
	}
	current := v.picked
	var chosen []string
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, env tui.Env) error {
		var err error
		chosen, err = tui.PickMany(ctx, env, v.st.Locale.Get("Reminders to show"), options, current)
		return err
	}, func(err error) tea.Msg { return pickedMsg{picked: chosen, err: err} })
}

// done marks the reminder of row done, or not done when it is.
func (v *view) done(row int) tea.Cmd {
	r, picked := v.items[row], v.picked
	loc := v.st.Locale
	status := loc.Get("Marked done: %s", what(v.st, r))
	if r.Done {
		status = loc.Get("Marked not done: %s", what(v.st, r))
	}
	return v.change(r, picked, api.DocumentsPatchReminderInput{Done: new(!r.Done)}, status)
}

// off turns the reminder of row off, or back on when it is.
func (v *view) off(row int) tea.Cmd {
	r, picked := v.items[row], v.picked
	loc := v.st.Locale
	status := loc.Get("Turned off: %s", what(v.st, r))
	if r.Disabled {
		status = loc.Get("Turned back on: %s", what(v.st, r))
	}
	return v.change(r, picked, api.DocumentsPatchReminderInput{Disabled: new(!r.Disabled)}, status)
}

// change changes r as in says, then reads the list again.
func (v *view) change(
	r api.DocumentsReminderOutput,
	picked []string,
	in api.DocumentsPatchReminderInput,
	status string,
) tea.Cmd {
	return func() tea.Msg {
		if _, err := v.o.patch(v.ctx, v.st, r.Id, in); err != nil {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return v.load(picked, tui.StatusMsg{Text: status, Level: tui.StatusGood})()
	}
}

// open shows the page of the reminder of row in the reader.
func (v *view) open(row int) tea.Cmd {
	return v.show(row, v.st.Printer.OpenMarkdown)
}

// print opens the page of the reminder of row as a preview, its pictures
// drawn.
func (v *view) print(row int) tea.Cmd {
	return v.show(row, v.st.Printer.PrintMarkdown)
}

// show shows the page of the reminder of row with show, one of the
// Printer's OpenMarkdown and PrintMarkdown.
func (v *view) show(
	row int,
	show func(context.Context, tui.Env, string, func(context.Context) (string, error), []string, output.Pictures) tea.Cmd,
) tea.Cmd {
	r := v.items[row]
	if r.Document == nil {
		return func() tea.Msg {
			return tui.StatusMsg{Text: v.st.Locale.Get("Nothing to open: no page"), Level: tui.StatusInfo}
		}
	}
	return show(v.ctx, v.env, what(v.st, r), func(ctx context.Context) (string, error) {
		page, err := v.o.r.PageMarkdown(ctx, *r.Document)
		return page.Markdown, err
	}, refs.PicturePrefixes, v.o.r.Picture)
}
