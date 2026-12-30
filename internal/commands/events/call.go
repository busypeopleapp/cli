package events

import (
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/callbots"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
)

func callCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  flagCall,
		Usage: loc.Get("See the call of an event, end it, and manage its bots"),
		Description: loc.Get(
			"For its organizer and those invited. Starting and joining it is done in the apps: bp events show --web opens the event there.",
		),
		Commands: []*cli.Command{callShowCommand(st), callEndCommand(st), callBotsCommand(st)},
	}
}

func callShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCall(st, &cli.Command{
		Name:  verbShow,
		Usage: loc.Get("Say where the call of an event stands, and who is in it"),
	}, func(ctx context.Context, o *opened, e *api.CalendarsEventOutput, occ *api.CalendarsOccurrenceOutput) error {
		c, err := o.call(ctx, e, occ)
		if err != nil {
			return err
		}
		fields := []output.Field{
			{Label: loc.Get("Event"), Value: title(st, e)},
			{Label: loc.Get("When"), Value: agenda.When(loc, *occ)},
			{Label: loc.Get("State"), Value: callState(st, c.State)},
			{Label: loc.Get("Opens"), Value: i18n.Moment(loc, c.OpensAt.Local())},
			{Label: loc.Get("Closes"), Value: i18n.Moment(loc, c.ClosesAt.Local())},
		}
		if c.Call != nil {
			fields = append(fields,
				output.Field{Label: loc.Get("Started"), Value: i18n.Moment(loc, c.Call.StartedAt.Local())},
				output.Field{Label: loc.Get("In it"), Value: strings.Join(o.inCall(ctx, c), ", ")},
			)
			if len(c.Call.Bots) > 0 {
				fields = append(fields,
					output.Field{Label: loc.Get("Bots"), Value: callbots.Names(loc, c.Call.Bots)})
			}
		}
		return st.Printer.Object(c, fields)
	})
}

func callEndCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onCall(st, &cli.Command{
		Name:  flagEnd,
		Usage: loc.Get("End the call of an event, for everyone"),
		Description: loc.Get(
			"For who started it and the organizer of the event. Asks first (--yes in scripts).",
		),
	}, func(ctx context.Context, o *opened, e *api.CalendarsEventOutput, occ *api.CalendarsOccurrenceOutput) error {
		name := title(st, e)
		c, err := o.call(ctx, e, occ)
		if err != nil {
			return err
		}
		if c.Call == nil {
			return exitcode.New(exitcode.NotFound, loc.Errorf("no call is going on in %s", name))
		}
		n := len(o.inCall(ctx, c))
		if err = st.Confirm(ctx, loc.GetN(
			"End the call of %s, with %d person in it?", "End the call of %s, with %d people in it?", n, name, n,
		)); err != nil {
			return err
		}
		if _, err = o.r.Client().CalendarsEventsIdCallEndPostWithResponse(ctx, e.Id,
			&api.CalendarsEventsIdCallEndPostParams{
				XBusypeopleWorkspace: o.r.Workspace(), Occurrence: occ.RecurrenceId,
			}); err != nil {
			return o.r.APIError(err)
		}
		return st.Printer.Message(c, loc.Get("the call of %s is over", name))
	})
}

// onCall completes cmd, about the call of an event: of an occurrence of
// one that repeats.
func onCall(
	st *app.State,
	cmd *cli.Command,
	run func(ctx context.Context, o *opened, e *api.CalendarsEventOutput, occ *api.CalendarsOccurrenceOutput) error,
) *cli.Command {
	cmd.Flags = []cli.Flag{callOccurrenceFlag(st)}
	return complete.Set(onEvent(st, cmd, 1,
		func(ctx context.Context, cmd *cli.Command, o *opened, e *api.CalendarsEventOutput, _ []string) error {
			occ, err := o.ofCall(ctx, cmd, e)
			if err != nil {
				return err
			}
			return run(ctx, o, e, occ)
		}), eventSpec(st))
}

func callOccurrenceFlag(st *app.State) cli.Flag {
	return occurrenceFlag(st.Locale.Get(
		"the call of the occurrence of this `day`: friday, 2026-12-24; the one now or the next otherwise"))
}

// ofCall is the occurrence of e whose call cmd is about: the one of
// --occurrence, else the one now or the next; e itself when it doesn't
// repeat.
func (o *opened) ofCall(
	ctx context.Context, cmd *cli.Command, e *api.CalendarsEventOutput,
) (*api.CalendarsOccurrenceOutput, error) {
	switch {
	case deref(e.Recurrence) == "" && cmd.IsSet(flagOccurrence):
		return nil, app.UsageError{
			Err: o.st.Locale.Errorf("%s doesn't repeat: leave --occurrence out", title(o.st, e)),
		}
	case deref(e.Recurrence) == "":
		return new(asOccurrence(e)), nil
	case cmd.IsSet(flagOccurrence):
		return o.named(ctx, e, cmd.String(flagOccurrence))
	}
	return o.now(ctx, e)
}

// now is the occurrence of e whose call one means: the one going on, else
// the next.
func (o *opened) now(ctx context.Context, e *api.CalendarsEventOutput) (*api.CalendarsOccurrenceOutput, error) {
	next, err := o.next(ctx, e)
	if err != nil {
		return nil, err
	}
	if len(next) == 0 {
		return nil, o.none(e)
	}
	return &next[0], nil
}

func (o *opened) call(
	ctx context.Context,
	e *api.CalendarsEventOutput,
	occ *api.CalendarsOccurrenceOutput,
) (*api.CalendarsEventCallOutput, error) {
	res, err := o.r.Client().CalendarsEventsIdCallGetWithResponse(ctx, e.Id, &api.CalendarsEventsIdCallGetParams{
		XBusypeopleWorkspace: o.r.Workspace(), Occurrence: occ.RecurrenceId,
	})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

// inCall names the people still in a call, once each whatever their
// devices.
func (o *opened) inCall(ctx context.Context, c *api.CalendarsEventCallOutput) []string {
	var ids []uuid.UUID
	guests := map[uuid.UUID]string{}
	for _, p := range c.Call.Participants {
		if p.LeftAt != nil || slices.Contains(ids, p.User) {
			continue
		}
		ids = append(ids, p.User)
		if p.External {
			guests[p.User] = deref(p.Name)
		}
	}
	// Without their names, people show as their ids.
	names, _ := o.r.MemberNames(ctx, guests, ids...)
	list := make([]string, len(ids))
	for i, id := range ids {
		list[i] = agenda.Person(names, id)
	}
	return list
}

func callState(st *app.State, state api.CalendarsEventCallOutputState) string {
	loc := st.Locale
	switch state {
	case api.CalendarsEventCallOutputStateEarly:
		return loc.Get("not open yet")
	case api.CalendarsEventCallOutputStateOpen:
		return loc.Get("open, nobody is in it")
	case api.CalendarsEventCallOutputStateOngoing:
		return loc.Get("going on")
	case api.CalendarsEventCallOutputStateOver:
		return loc.Get("over")
	default:
		return string(state)
	}
}
