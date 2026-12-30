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
	"busypeople.tech/cli/internal/exitcode"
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

// View is the interactive list of the user's reminders: a table whose keys
// pick the states shown, mark a reminder done and turn it off, and whose
// Enter shows the details of a reminder over it.
type View struct {
	ctx    context.Context //nolint:containedctx // A Bubble Tea model's commands need it.
	st     *app.State
	o      *opened
	env    tui.Env
	opts   paging.Options
	picked []string
	items  []api.DocumentsReminderOutput
	table  *tui.Table
	keys   tui.Keys
	// details is the reminder shown over the table, nil for none.
	details *details
}

// loadedMsg is the list read again, after a change or a new choice of
// states, and what to say about the change.
type loadedMsg struct {
	picked []string
	items  []api.DocumentsReminderOutput
	// details is the reminder changed, when its details show.
	details *details
	// gone is that the reminder is no longer there: its details close.
	gone   bool
	status tui.StatusMsg
	err    error
}

// pickedMsg is the states chosen with f.
type pickedMsg struct {
	picked []string
	err    error
}

// NewView reads the reminders in the states picked, the overdue and upcoming
// ones without any, and returns the view that shows them.
func NewView(ctx context.Context, st *app.State, env tui.Env, opts paging.Options, picked []string) (*View, error) {
	o, err := open(ctx, st)
	if err != nil {
		return nil, err
	}
	if len(picked) == 0 {
		picked = viewStates
	}
	items, err := o.fetchStates(ctx, st, opts, picked)
	if err != nil {
		return nil, err
	}
	v := &View{
		ctx: ctx, st: st, o: o, env: env, opts: opts, picked: picked, items: items, keys: tui.NewKeys(env.Locale),
	}
	loc := st.Locale
	v.table = tui.NewTable(env, []string{loc.Get("WHEN"), loc.Get("WHAT"), loc.Get("FROM"), loc.Get("STATE")},
		v.rows()).Title(v.title()).
		OnPreview(func(row int) tea.Cmd { return v.openPage(v.items[row], st.Printer.PrintMarkdown) }).
		OnOpen(func(row int) tea.Cmd { return v.showDetails(v.items[row]) }).OpenHelp(loc.Get("details")).
		Actions(
			tui.Action{Key: key.NewBinding(key.WithKeys("f"), key.WithHelp("f", loc.Get("states"))), Run: v.pick},
			tui.Action{
				Key: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", loc.Get("done"))),
				Run: func(row int) tea.Cmd { return v.done(v.items[row]) },
			},
			tui.Action{
				Key: key.NewBinding(key.WithKeys("x"), key.WithHelp("x", loc.Get("off"))),
				Run: func(row int) tea.Cmd { return v.off(v.items[row]) },
			},
		)
	return v, nil
}

// Init starts nothing.
func (v *View) Init() tea.Cmd {
	return nil
}

// Update takes what was read, and hands the keys to the details, else to the
// table.
func (v *View) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		v.env.Width, v.env.Height = msg.Width, msg.Height
		v.table.Update(msg)
		if v.details != nil {
			v.details.pager.Update(msg)
		}
		return v, nil
	case detailsMsg:
		v.open(msg.details)
		return v, nil
	case loadedMsg:
		v.loaded(msg)
		return v, nil
	case pickedMsg:
		if msg.err != nil {
			return v, nil // Aborted: the states stay.
		}
		return v, v.load(msg.picked, tui.StatusMsg{})
	case tea.KeyPressMsg:
		if v.details != nil && key.Matches(msg, v.keys.Quit) && msg.String() != "ctrl+c" {
			v.details = nil
			return v, nil
		}
	}
	if v.details != nil {
		_, cmd := v.details.pager.Update(msg)
		return v, cmd
	}
	_, cmd := v.table.Update(msg)
	return v, cmd
}

// View draws the details, else the table.
func (v *View) View() tea.View {
	if v.details != nil {
		return v.details.pager.View()
	}
	return v.table.View()
}

// showView runs a View until the user leaves it.
func showView(ctx context.Context, st *app.State, env tui.Env, opts paging.Options, picked []string) error {
	v, err := NewView(ctx, st, env, opts, picked)
	if err != nil {
		return err
	}
	_, err = env.Run(ctx, v)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// loaded shows the list read again, and what to say about it where the user
// is.
func (v *View) loaded(msg loadedMsg) {
	status := msg.status
	if msg.err != nil {
		status = tui.StatusMsg{Text: msg.err.Error(), Level: tui.StatusBad}
	} else {
		v.picked, v.items = msg.picked, msg.items
		v.table.Title(v.title())
		v.table.SetRows(v.rows())
	}
	if msg.gone {
		v.details = nil
	}
	if v.details != nil && msg.details != nil {
		v.open(msg.details)
	}
	switch {
	case status.Text == "":
	case v.details != nil:
		v.details.pager.Update(status)
	default:
		v.table.Update(status)
	}
}

// rows are the table's rows, one per item.
func (v *View) rows() [][]string {
	now := time.Now()
	rows := make([][]string, len(v.items))
	for i, r := range v.items {
		rows[i] = []string{due(v.st.Locale, r), v.o.what(v.st, r), v.o.source(v.st, r), stateOf(v.st, r, now)}
	}
	return rows
}

// title names the states shown.
func (v *View) title() string {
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
func (v *View) load(picked []string, status tui.StatusMsg) tea.Cmd {
	return func() tea.Msg {
		items, err := v.o.fetchStates(v.ctx, v.st, v.opts, picked)
		return loadedMsg{picked: picked, items: items, status: status, err: err}
	}
}

// pick asks for the states to show.
func (v *View) pick(int) tea.Cmd {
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

// done marks r done, or not done when it is.
func (v *View) done(r api.DocumentsReminderOutput) tea.Cmd {
	loc := v.st.Locale
	status := loc.Get("Marked done: %s", v.o.what(v.st, r))
	if r.Done {
		status = loc.Get("Marked not done: %s", v.o.what(v.st, r))
	}
	return v.change(r, api.DocumentsPatchReminderInput{Done: new(!r.Done)}, status)
}

// off turns r off, or back on when it is.
func (v *View) off(r api.DocumentsReminderOutput) tea.Cmd {
	loc := v.st.Locale
	status := loc.Get("Turned off: %s", v.o.what(v.st, r))
	if r.Disabled {
		status = loc.Get("Turned back on: %s", v.o.what(v.st, r))
	}
	return v.change(r, api.DocumentsPatchReminderInput{Disabled: new(!r.Disabled)}, status)
}

// change changes r as in says, then reads the list again, and its details
// when they show.
func (v *View) change(r api.DocumentsReminderOutput, in api.DocumentsPatchReminderInput, status string) tea.Cmd {
	picked, shown := v.picked, v.details
	return func() tea.Msg {
		changed, err := v.o.patch(v.ctx, v.st, r.Id, in)
		if isGone(err) {
			return v.gone(picked, err)
		}
		if err != nil {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return v.reload(picked, shown, &changed, status)
	}
}

// reload reads the list again after changed was, with its details when
// they were shown, and says status.
func (v *View) reload(
	picked []string,
	shown *details,
	changed *api.DocumentsReminderOutput,
	status string,
) loadedMsg {
	items, err := v.o.fetchStates(v.ctx, v.st, v.opts, picked)
	msg := loadedMsg{
		picked: picked, items: items, err: err, status: tui.StatusMsg{Text: status, Level: tui.StatusGood},
	}
	if shown != nil {
		msg.details = v.describe(v.ctx, *changed, shown.reminder.Link)
	}
	return msg
}

// gone reads the list again once a reminder of it is no longer there, as err
// says.
func (v *View) gone(picked []string, err error) loadedMsg {
	items, errFetch := v.o.fetchStates(v.ctx, v.st, v.opts, picked)
	return loadedMsg{
		picked: picked, items: items, err: errFetch, gone: true,
		status: tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad},
	}
}

// isGone tells whether err is that of a reminder no longer there.
func isGone(err error) bool {
	e, ok := errors.AsType[*exitcode.Error](err)
	return ok && e.ExitCode() == exitcode.NotFound
}

// openPage shows the page or the description of r with show, one of the
// Printer's OpenMarkdown and PrintMarkdown (its pictures drawn). A comment is
// not read alone.
func (v *View) openPage(
	r api.DocumentsReminderOutput,
	show func(context.Context, tui.Env, string, func(context.Context) (string, error), []string, output.Pictures) tea.Cmd,
) tea.Cmd {
	if p, _ := v.o.place(&r); r.Document == nil || p.Profile == refs.ProfileComment {
		return func() tea.Msg {
			return tui.StatusMsg{Text: v.st.Locale.Get("Nothing to open: no page"), Level: tui.StatusInfo}
		}
	}
	return show(v.ctx, v.env, v.o.what(v.st, r), func(ctx context.Context) (string, error) {
		page, err := v.o.r.PageMarkdown(ctx, *r.Document)
		return page.Markdown, err
	}, refs.PicturePrefixes, v.o.r.Picture)
}
