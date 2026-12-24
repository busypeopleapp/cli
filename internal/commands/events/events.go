// Package events is bp events: the events of the calendars, one or a
// series, created, changed, deleted, the invitations to them and their
// calls.
package events

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

// Command is bp events.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "events",
		Aliases: []string{"ev"},
		Usage:   loc.Get("The events of the calendars, and my invitations"),
		Description: loc.Get(
			"An event is named by its id, which bp events ls and the completion give. The occurrences of one that repeats share its id: --occurrence names one of them, by its day.",
		),
		Commands: []*cli.Command{
			listCommand(st),
			showCommand(st),
			createCommand(st),
			updateCommand(st),
			deleteCommand(st),
			answerCommand(st),
			invitationsCommand(st),
			callCommand(st),
			streamCommand(st),
		},
	}
}

const (
	verbShow = "show"

	flagFrom       = "from"
	flagTo         = "to"
	flagOccurrence = "occurrence"
)

// The days read at once: without --to, and at most.
const (
	listDays = 30
	maxDays  = 366
)

// momentFormat is a date and time.
const momentFormat = "2006-01-02 15:04"

// opened is a session on the workspace.
type opened struct {
	st     *app.State
	r      *refs.Resolver
	agenda agenda.Client
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	r := refs.New(st, ws, c)
	return &opened{st: st, r: r, agenda: agenda.Client{St: st, WS: ws, R: r}}, nil
}

// event reads the event ref names.
func (o *opened) event(ctx context.Context, ref string) (*api.CalendarsEventOutput, error) {
	id, err := uuid.Parse(ref)
	if err != nil {
		return nil, app.UsageError{Err: o.st.Locale.Errorf("%s is not the id of an event: see bp events ls", ref)}
	}
	res, err := o.r.Client().CalendarsEventsIdGetWithResponse(ctx, id,
		&api.CalendarsEventsIdGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

// onEvent completes cmd, whose first argument is an event, and gives it to
// run. Without arguments, fields are asked for after the event.
func onEvent(
	st *app.State,
	cmd *cli.Command,
	most int,
	run func(ctx context.Context, cmd *cli.Command, o *opened, e *api.CalendarsEventOutput, args []string) error,
	fields ...app.Field,
) *cli.Command {
	if cmd.ArgsUsage == "" {
		cmd.ArgsUsage = st.Locale.Get("<event>")
	}
	fields = append([]app.Field{{
		Title: st.Locale.Get("Event"), Required: true, Complete: agenda.CompleteEvents(st),
	}}, fields...)
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd, fields...)
		if err != nil {
			return err
		}
		if len(args) == 0 || len(args) > most {
			return usage(st, cmd)
		}
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		e, err := o.event(ctx, args[0])
		if err != nil {
			return err
		}
		return run(ctx, cmd, o, e, args[1:])
	}
	return cmd
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the events of a calendar, or of all those I show"),
		ArgsUsage: loc.Get("[calendar]"),
		Description: loc.Get(
			"The next 30 days without --from and --to. bp calendar shows them full screen, bp projects calendar those of a project.",
		),
		Flags: rangeFlags(st),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 1 {
				return usage(st, cmd)
			}
			from, to, err := days(st, cmd, listDays)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			var events []agenda.Event
			if ref := cmd.Args().First(); ref != "" {
				c, errCalendar := o.r.Calendar(ctx, ref)
				if errCalendar != nil {
					return errCalendar
				}
				events, err = o.agenda.CalendarEvents(ctx, *c, from, to)
			} else {
				events, err = o.agenda.Events(ctx, from, to)
			}
			if err != nil {
				return err
			}
			w := st.Printer.List(
				loc.Get("ID"), loc.Get("WHEN"), loc.Get("WHAT"), loc.Get("WHERE"), loc.Get("CALENDAR"),
				loc.Get("STATE"), loc.Get("REPEATS"),
			).Empty(loc.Get("No event."))
			for _, e := range events {
				occ := e.CalendarsOccurrenceOutput
				if err = w.Add(e, e.Event.String(), agenda.When(loc, occ), agenda.Title(loc, occ), agenda.Place(occ),
					e.CalendarName, agenda.State(loc, occ), repeats(st, occ)); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteCalendars(st)}})
}

// repeats says how the series of an occurrence repeats; one changed on its
// own only says it is of a series.
func repeats(st *app.State, occ api.CalendarsOccurrenceOutput) string {
	switch {
	case occ.Series == nil:
		return ""
	case occ.Details == nil || deref(occ.Details.Recurrence) == "":
		return st.Locale.Get("yes")
	default:
		return agenda.Repeats(st.Locale, *occ.Details.Recurrence)
	}
}

func rangeFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	return []cli.Flag{
		&cli.StringFlag{Name: flagFrom, Usage: loc.Get("from this `day`: today (the default), 2026-12-01, -7d...")},
		&cli.StringFlag{Name: flagTo, Usage: loc.Get("up to this `day`, excluded, 366 days after --from at most")},
	}
}

// days are those --from and --to give: from today, for length days, by
// default.
func days(st *app.State, cmd *cli.Command, length int) (time.Time, time.Time, error) {
	loc, now := st.Locale, time.Now()
	from := when.Day(now)
	var err error
	if cmd.IsSet(flagFrom) {
		if from, err = day(cmd.String(flagFrom), now); err != nil {
			return from, from, app.UsageError{
				Err: loc.Errorf("--from takes a day, such as today, 2026-12-01 or -7d"),
			}
		}
	}
	to := from.AddDate(0, 0, length)
	if cmd.IsSet(flagTo) {
		if to, err = day(cmd.String(flagTo), now); err != nil {
			return from, to, app.UsageError{Err: loc.Errorf("--to takes a day, such as 2026-12-31 or +2w")}
		}
	}
	if !to.After(from) || to.After(from.AddDate(0, 0, maxDays)) {
		return from, to, app.UsageError{Err: loc.Errorf("--to is 1 to 366 days after --from")}
	}
	return from, to, nil
}

// day reads a day: a date, a word, an offset or a day of the week.
func day(text string, now time.Time) (time.Time, error) {
	t, err := when.Parse(text, now, false)
	if err != nil {
		t, _, err = when.Moment(text, now)
	}
	return when.Day(t.Local()), err //nolint:wrapcheck // The caller says what it takes.
}

// me is the user; nobody when the session doesn't say.
func (o *opened) me(ctx context.Context) uuid.UUID {
	m, err := o.r.Member(ctx, refs.Me)
	if err != nil {
		return uuid.Nil
	}
	return m.ID
}

// asOccurrence is e as the calendars list it, for what words an event.
func asOccurrence(e *api.CalendarsEventOutput) api.CalendarsOccurrenceOutput {
	return api.CalendarsOccurrenceOutput{
		AllDay: e.AllDay, Start: e.Start, End: e.End, Event: e.Id, Calendar: e.Calendar, Busy: e.Busy,
		Status: api.CalendarsOccurrenceOutputStatus(e.Status), Series: e.Series, RecurrenceId: e.RecurrenceId,
	}
}

func title(st *app.State, e *api.CalendarsEventOutput) string {
	text := strings.Join(strings.Fields(agenda.Clean(e.Title)), " ")
	if e.Masked {
		text = ""
	}
	return cmp.Or(text, st.Locale.Get("busy"))
}

// zone is the local time zone, UTC when the computer doesn't tell.
func zone(st *app.State) string {
	return cmp.Or(st.Zone, "UTC")
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// given tells whether one of the flags is set.
func given(cmd *cli.Command, flags ...string) bool {
	return slices.ContainsFunc(flags, cmd.IsSet)
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
