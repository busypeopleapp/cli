// Package calendar is bp calendar: the agenda, the user's calendars and
// those they subscribe to, their feeds and app passwords, the time events
// take and when two people are free.
package calendar

import (
	"context"
	"errors"
	"slices"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/when"
)

// Command is bp calendar.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "calendar",
		Aliases: []string{"cal"},
		Usage:   loc.Get("My agenda, and the calendars"),
		Description: loc.Get(
			"Without a subcommand, the events of my calendars this week, but of those I hide: full screen in the interactive mode, where d, w and m show a day, a week or a month, n and p the next and previous one, t today, and Enter an event. A calendar is named by its name, its id, or default for my default one.",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagDay, Local: true, Usage: loc.Get("shows a day")},
			&cli.BoolFlag{Name: flagWeek, Local: true, Usage: loc.Get("shows a week, from Monday (the default)")},
			&cli.BoolFlag{Name: flagMonth, Local: true, Usage: loc.Get("shows a month")},
			dateFlag(st),
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runAgenda(ctx, st, cmd) },
		Commands: []*cli.Command{
			listCommand(st),
			showCommand(st),
			createCommand(st),
			updateCommand(st),
			deleteCommand(st),
			displayCommand(st),
			hideCommand(st),
			subscribeCommand(st),
			unsubscribeCommand(st),
			feedCommand(st),
			statsCommand(st),
			freeCommand(st),
			passwordsCommand(st),
		},
	}
}

const (
	verbList   = "list"
	verbShow   = "show"
	verbCreate = "create"
	verbDelete = "delete"
	aliasRm    = "rm"

	flagDay   = "day"
	flagWeek  = "week"
	flagMonth = "month"
	flagDate  = "date"
)

// momentFormat is a date and time.
const momentFormat = "2006-01-02 15:04"

// opened is a session on the workspace.
type opened struct {
	st *app.State
	ws *session.Workspace
	r  *refs.Resolver
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{st: st, ws: ws, r: refs.New(st, ws, c)}, nil
}

// onCalendar completes cmd, whose only argument is a calendar, asked for
// without it in the interactive mode, and gives it to run.
func onCalendar(
	st *app.State,
	cmd *cli.Command,
	values complete.Func,
	run func(ctx context.Context, cmd *cli.Command, o *opened, c *api.CalendarsCalendarOutput) error,
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<calendar>")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd, app.Field{Title: st.Locale.Get("Calendar"), Required: true, Complete: values})
		if err != nil {
			return err
		}
		if len(args) != 1 {
			return usage(st, cmd)
		}
		o, err := open(ctx, st)
		if err != nil {
			return err
		}
		c, err := o.r.Calendar(ctx, args[0])
		if err != nil {
			return err
		}
		return run(ctx, cmd, o, c)
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{values}})
}

func runAgenda(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() > 0 {
		return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	spans := map[string]agenda.Span{flagDay: agenda.Day, flagWeek: agenda.Week, flagMonth: agenda.Month}
	span := agenda.Week
	given := 0
	for name, s := range spans {
		if cmd.Bool(name) {
			span = s
			given++
		}
	}
	if given > 1 {
		return app.UsageError{Err: loc.Errorf("give one of --day, --week and --month")}
	}
	day, err := dayOf(st, cmd)
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	client := agenda.Client{St: st, WS: o.ws, R: o.r}
	if env, views := st.Printer.Views(); views {
		viewCtx, stop := context.WithCancel(ctx)
		defer stop()
		_, err = env.Run(viewCtx, agenda.New(viewCtx, env, client, agenda.Options{Span: span, Day: day, Watch: true}))
		if errors.Is(err, tui.ErrAborted) {
			return nil
		}
		return err
	}
	from, to := span.Range(day)
	events, err := client.Events(ctx, from, to)
	if err != nil {
		return err
	}
	w := st.Printer.List(
		loc.Get("ID"), loc.Get("WHEN"), loc.Get("WHAT"), loc.Get("WHERE"), loc.Get("CALENDAR"), loc.Get("STATE"),
	).Empty(loc.Get("No event."))
	for _, e := range events {
		occ := e.CalendarsOccurrenceOutput
		if err = w.Add(e, e.Event.String(), agenda.When(loc, occ), agenda.Title(loc, occ), agenda.Place(occ),
			e.CalendarName, agenda.State(loc, occ)); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

func dateFlag(st *app.State) cli.Flag {
	return &cli.StringFlag{
		Name: flagDate, Local: true,
		Usage: st.Locale.Get("the one of this `day`: today (the default), tomorrow, friday, 2026-12-24, +2w..."),
	}
}

// dayOf is the day --date names, today without it.
func dayOf(st *app.State, cmd *cli.Command) (time.Time, error) {
	now := time.Now()
	if !cmd.IsSet(flagDate) {
		return when.Day(now), nil
	}
	day, err := when.Parse(cmd.String(flagDate), now, false)
	if err != nil {
		if day, _, err = when.Moment(cmd.String(flagDate), now); err != nil {
			return day, app.UsageError{Err: st.Locale.Errorf("--date takes a day, such as today, friday or 2026-12-24")}
		}
	}
	return when.Day(day.Local()), nil
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	const flagShared, flagMember = "shared", "member"
	return complete.Set(&cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List my calendars and those I subscribed to, or the ones to subscribe to"),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagShared, Usage: loc.Get("lists every shared calendar of the workspace")},
			&cli.StringFlag{Name: flagMember, Usage: loc.Get("lists the calendars of this `member`")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			if cmd.Bool(flagShared) && cmd.IsSet(flagMember) {
				return app.UsageError{Err: loc.Errorf("give --shared or --member, not both")}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			var list []api.CalendarsCalendarOutput
			switch {
			case cmd.Bool(flagShared):
				list, err = o.r.SharedCalendars(ctx)
			case cmd.IsSet(flagMember):
				var m *refs.Member
				if m, err = o.r.Member(ctx, cmd.String(flagMember)); err == nil {
					list, err = o.r.MemberCalendars(ctx, m.ID)
				}
			default:
				list, err = o.r.Calendars(ctx)
			}
			if err != nil {
				return err
			}
			return o.print(ctx, list)
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagMember: refs.CompleteMembers(st)}})
}

// print prints a list of calendars.
func (o *opened) print(ctx context.Context, list []api.CalendarsCalendarOutput) error {
	loc := o.st.Locale
	owners := o.owners(ctx, list...)
	w := o.st.Printer.List(
		loc.Get("ID"), loc.Get("NAME"), loc.Get("OF"), loc.Get("I CAN"), loc.Get("IN MY LIST"), loc.Get("COLOR"),
	).Empty(loc.Get("No calendar."))
	for _, c := range list {
		listed := loc.Get("no")
		switch {
		case c.Hidden:
			listed = loc.Get("hidden")
		case c.Subscribed:
			listed = loc.Get("yes")
		}
		if err := w.Add(c, c.Id.String(), o.r.CalendarName(c), o.ownerOf(c, owners), o.can(c), listed,
			color(c)); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// owners names the members whose calendars are in list.
func (o *opened) owners(ctx context.Context, list ...api.CalendarsCalendarOutput) map[uuid.UUID]string {
	var ids []uuid.UUID
	for _, c := range list {
		if c.Owner != nil && !refs.MyCalendar(c) && !slices.Contains(ids, *c.Owner) {
			ids = append(ids, *c.Owner)
		}
	}
	// Without their names, people show as their ids.
	names, _ := o.r.MemberNames(ctx, nil, ids...)
	return names
}

func (o *opened) ownerOf(c api.CalendarsCalendarOutput, names map[uuid.UUID]string) string {
	switch {
	case refs.MyCalendar(c):
		return o.st.Locale.Get("me")
	case c.Owner == nil:
		return o.st.Locale.Get("the workspace")
	case names[*c.Owner] != "":
		return names[*c.Owner]
	default:
		return c.Owner.String()
	}
}

// can says the most the user may do on a calendar.
func (o *opened) can(c api.CalendarsCalendarOutput) string {
	switch {
	case c.CanManage:
		return o.st.Locale.Get("manage it")
	case c.CanEdit:
		return o.st.Locale.Get("change its events")
	case c.Access == api.Busy:
		return o.st.Locale.Get("see when it is busy")
	default:
		return o.st.Locale.Get("read its events")
	}
}

// color is the color a calendar shows in for the user.
func color(c api.CalendarsCalendarOutput) string {
	if own := deref(c.PrefColor); own != "" {
		return own
	}
	return deref(c.Color)
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
