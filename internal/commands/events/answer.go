package events

import (
	"context"
	"errors"
	"strings"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/tui"
)

const (
	flagComment = "comment"
	flagRemove  = "remove"
	flagAnswer  = "answer"
	anyAnswer   = "any"
)

// answers are the words of an answer, and the server's.
var answers = map[string]api.CalendarsPutAnswerInputAnswer{
	"yes":   api.CalendarsPutAnswerInputAnswerAccepted,
	"no":    api.CalendarsPutAnswerInputAnswerDeclined,
	"maybe": api.CalendarsPutAnswerInputAnswerTentative,
}

func answerCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(onEvent(st, &cli.Command{
		Name:      flagAnswer,
		Usage:     loc.Get("Answer an invitation"),
		ArgsUsage: loc.Get("<event> <yes|no|maybe>"),
		Description: loc.Get(
			"For an event that repeats, the answer is to all of it, or to the one --occurrence names. The organizer is told.",
		),
		Flags: []cli.Flag{
			occurrenceFlag(
				loc.Get("answers for the occurrence of this `day` only: friday, 2026-12-24, 2026-12-24 09:00")),
			&cli.StringFlag{Name: flagComment, Usage: loc.Get("adds a `note` for the organizer, up to 500 characters")},
			&cli.BoolFlag{Name: flagRemove, Usage: loc.Get("with no: takes the event out of my calendar too")},
		},
	}, 2, func(ctx context.Context, cmd *cli.Command, o *opened, e *api.CalendarsEventOutput, args []string) error {
		if len(args) != 1 {
			return usage(st, cmd)
		}
		answer, ok := answers[strings.ToLower(args[0])]
		if !ok {
			return app.UsageError{Err: loc.Errorf("answer yes, no or maybe")}
		}
		if cmd.Bool(flagRemove) {
			return o.remove(ctx, cmd, e, answer)
		}
		body := api.CalendarsPutAnswerInput{Answer: answer}
		if cmd.IsSet(flagComment) {
			body.Comment = new(cmd.String(flagComment))
		}
		name := title(st, e)
		if cmd.IsSet(flagOccurrence) {
			if deref(e.Recurrence) == "" {
				return app.UsageError{Err: loc.Errorf("%s doesn't repeat: leave --occurrence out", name)}
			}
			occ, err := o.named(ctx, e, cmd.String(flagOccurrence))
			if err != nil {
				return err
			}
			body.Occurrence = occ.RecurrenceId
			name = loc.Get("%s on %s", name, agenda.When(loc, *occ))
		}
		changed, err := o.answer(ctx, e.Id, body)
		if err != nil {
			return err
		}
		return st.Printer.Message(changed, loc.Get("%s: %s", name, agenda.Answer(loc, string(answer))))
	}, app.Field{Title: loc.Get("Answer"), Required: true, Choices: []tui.Option[string]{
		{Label: loc.Get("yes"), Value: "yes"}, {Label: loc.Get("maybe"), Value: "maybe"},
		{Label: loc.Get("no"), Value: "no"},
	}}), complete.Spec{
		Args:  []complete.Func{agenda.CompleteEvents(st), complete.Words("yes", "no", "maybe")},
		Flags: map[string]complete.Func{flagOccurrence: completeOccurrences(st)},
	})
}

// remove takes an event the user declines out of their calendar.
func (o *opened) remove(
	ctx context.Context,
	cmd *cli.Command,
	e *api.CalendarsEventOutput,
	answer api.CalendarsPutAnswerInputAnswer,
) error {
	loc := o.st.Locale
	if answer != api.CalendarsPutAnswerInputAnswerDeclined || given(cmd, flagOccurrence, flagComment) {
		return app.UsageError{Err: loc.Errorf("--remove goes with no, for the whole event and without --comment")}
	}
	if _, err := o.r.Client().CalendarsEventsIdAnswerDeleteWithResponse(ctx, e.Id,
		&api.CalendarsEventsIdAnswerDeleteParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
		return o.r.APIError(err)
	}
	return o.st.Printer.Message(e, loc.Get("%s declined, and out of your calendar", title(o.st, e)))
}

func (o *opened) answer(
	ctx context.Context,
	event uuid.UUID,
	body api.CalendarsPutAnswerInput,
) (*api.CalendarsEventOutput, error) {
	res, err := o.r.Client().CalendarsEventsIdAnswerPutWithResponse(ctx, event,
		&api.CalendarsEventsIdAnswerPutParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

func invitationsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    "invitations",
		Aliases: []string{"inv"},
		Usage:   loc.Get("List the events I am invited to and have not answered"),
		Description: loc.Get(
			"Those of the coming year without --from and --to; an event that repeats shows once, at its next occurrence with that answer. In the interactive mode, y, m and n answer yes, maybe or no to all of the event selected.",
		),
		Flags: append(rangeFlags(st), &cli.StringFlag{
			Name:  flagAnswer,
			Usage: loc.Get("those I answered `so` instead: yes, no, maybe, or any"),
		}),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			answer, err := asked(st, cmd)
			if err != nil {
				return err
			}
			from, to, err := days(st, cmd, maxDays-1)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			list, err := o.invitations(ctx, from, to, answer)
			if err != nil {
				return err
			}
			list = first(list)
			if env, views := st.Printer.Views(); views && len(list) > 0 {
				return o.view(ctx, env, list)
			}
			w := st.Printer.List(append([]string{loc.Get("ID")}, columns(st)...)...).Empty(loc.Get("No invitation."))
			for _, occ := range list {
				if err = w.Add(occ, append([]string{occ.Event.String()}, row(st, occ)...)...); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Flags: map[string]complete.Func{
		flagAnswer: complete.Words("yes", "no", "maybe", anyAnswer),
	}})
}

// asked is the answer of the invitations to list: none yet by default,
// empty for any.
func asked(st *app.State, cmd *cli.Command) (string, error) {
	if !cmd.IsSet(flagAnswer) {
		return string(api.CalendarsAttendeeOutputAnswerNeedsAction), nil
	}
	word := strings.ToLower(cmd.String(flagAnswer))
	said, ok := answers[word]
	if !ok && word != anyAnswer {
		return "", app.UsageError{Err: st.Locale.Errorf("--answer takes yes, no, maybe or any")}
	}
	return string(said), nil
}

// first keeps the first occurrence of each event.
func first(list []api.CalendarsOccurrenceOutput) []api.CalendarsOccurrenceOutput {
	seen := map[uuid.UUID]bool{}
	var kept []api.CalendarsOccurrenceOutput
	for _, occ := range list {
		if !seen[occ.Event] {
			seen[occ.Event] = true
			kept = append(kept, occ)
		}
	}
	return kept
}

// columns are the labels of the invitations, but their ids.
func columns(st *app.State) []string {
	loc := st.Locale
	return []string{loc.Get("WHEN"), loc.Get("WHAT"), loc.Get("WHERE"), loc.Get("REPEATS"), loc.Get("STATE")}
}

func row(st *app.State, occ api.CalendarsOccurrenceOutput) []string {
	loc := st.Locale
	return []string{
		agenda.When(loc, occ), agenda.Title(loc, occ), agenda.Place(occ), repeats(st, occ), agenda.State(loc, occ),
	}
}

// view is the list of invitations, answered with a key.
type view struct {
	ctx   context.Context // Its answers end with the view.
	o     *opened
	list  []api.CalendarsOccurrenceOutput
	table *tui.Table
}

// answeredMsg is an answer given to the invitation of a row, or why not.
type answeredMsg struct {
	row    int
	answer string
	err    error
}

func (o *opened) view(ctx context.Context, env tui.Env, list []api.CalendarsOccurrenceOutput) error {
	loc := o.st.Locale
	v := &view{ctx: ctx, o: o, list: list}
	binding := func(k, help string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, help)) }
	v.table = tui.NewTable(env, columns(o.st), v.rows()).Title(loc.Get("Invitations")).NoOpen().Actions(
		tui.Action{Key: binding("y", loc.Get("yes")), Run: v.say(api.CalendarsPutAnswerInputAnswerAccepted)},
		tui.Action{Key: binding("m", loc.Get("maybe")), Run: v.say(api.CalendarsPutAnswerInputAnswerTentative)},
		tui.Action{Key: binding("n", loc.Get("no")), Run: v.say(api.CalendarsPutAnswerInputAnswerDeclined)},
		tui.Action{Key: binding("o", loc.Get("open in the browser")), Run: v.browse},
	)
	_, err := env.Run(ctx, v)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// Init starts nothing.
func (v *view) Init() tea.Cmd {
	return nil
}

// Update shows the answers given, and hands the rest to the table.
func (v *view) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	done, ok := msg.(answeredMsg)
	if !ok {
		_, cmd := v.table.Update(msg)
		return v, cmd
	}
	loc := v.o.st.Locale
	status := tui.StatusMsg{Level: tui.StatusBad}
	if done.err != nil {
		status.Text = done.err.Error()
	} else {
		v.list[done.row].Answer = &done.answer
		v.table.SetRows(v.rows())
		status = tui.StatusMsg{
			Text:  loc.Get("%s: %s", agenda.Title(loc, v.list[done.row]), agenda.Answer(loc, done.answer)),
			Level: tui.StatusGood,
		}
	}
	v.table.Update(status)
	return v, nil
}

// View draws the table.
func (v *view) View() tea.View {
	return v.table.View()
}

func (v *view) rows() [][]string {
	rows := make([][]string, len(v.list))
	for i, occ := range v.list {
		rows[i] = row(v.o.st, occ)
	}
	return rows
}

// say answers the invitation of a row.
func (v *view) say(answer api.CalendarsPutAnswerInputAnswer) func(row int) tea.Cmd {
	return func(row int) tea.Cmd {
		event := v.list[row].Event
		return func() tea.Msg {
			_, err := v.o.answer(v.ctx, event, api.CalendarsPutAnswerInput{Answer: answer})
			return answeredMsg{row: row, answer: string(answer), err: err}
		}
	}
}

func (v *view) browse(row int) tea.Cmd {
	occ := v.list[row]
	return func() tea.Msg {
		link := v.o.r.EventLink(occ.Event, occ.Calendar).URL
		if v.o.st.OpenURL == nil {
			return tui.StatusMsg{Text: link}
		}
		if err := v.o.st.OpenURL(link); err != nil {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return tui.StatusMsg{Text: v.o.st.Locale.Get("Opened %s", link), Level: tui.StatusGood}
	}
}
