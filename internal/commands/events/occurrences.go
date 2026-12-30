package events

import (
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
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/when"
)

// flagScope says what of a series a change is about.
const flagScope = "scope"

// The scopes, the server's.
const (
	scopeOne       = "one"
	scopeFollowing = "following"
	scopeAll       = "all"
)

// The most occurrences offered, and how many days around an exact start
// they are searched: one moved keeps the start it had.
const (
	offered    = 20
	aroundDays = maxDays / 2
)

// target is what a change is about: an event, a whole series, one of its
// occurrences, or that one and those after it.
type target struct {
	event *api.CalendarsEventOutput
	scope string
	// occurrence is the original start of the one named; nil for all.
	occurrence *time.Time
	// at is when the target is, before the change.
	at api.CalendarsOccurrenceOutput
}

func occurrenceFlag(usage string) cli.Flag {
	return &cli.StringFlag{Name: flagOccurrence, Usage: usage}
}

func scopeFlag(st *app.State) cli.Flag {
	return &cli.StringFlag{Name: flagScope, Usage: st.Locale.Get(
		"`what` of an event that repeats: one (the default with --occurrence), following (that one and those after it) or all",
	)}
}

// eventSpec completes the commands about an event, and its occurrences.
func eventSpec(st *app.State) complete.Spec {
	return complete.Spec{
		Args: []complete.Func{agenda.CompleteEvents(st)},
		Flags: map[string]complete.Func{
			flagOccurrence: completeOccurrences(st),
			flagScope:      complete.Words(scopeOne, scopeFollowing, scopeAll),
		},
	}
}

// completeOccurrences completes the days of the next occurrences of the
// event given.
func completeOccurrences(st *app.State) complete.Func {
	return refs.Cached(st, func(cmd *cli.Command) string { return "occurrences " + cmd.Args().First() },
		func(ctx context.Context, r *refs.Resolver, cmd *cli.Command) ([]complete.Value, error) {
			o := &opened{st: st, r: r, agenda: agenda.Client{St: st, R: r}}
			e, err := o.event(ctx, cmd.Args().First())
			if err != nil {
				return nil, err
			}
			next, err := o.next(ctx, e)
			if err != nil {
				return nil, err
			}
			var values []complete.Value
			for _, occ := range next {
				first, _ := agenda.Days(occ)
				values = append(values, complete.Value{
					Value: first.Format(time.DateOnly), Description: agenda.When(st.Locale, occ),
				})
			}
			return slices.CompactFunc(values, func(a, b complete.Value) bool { return a.Value == b.Value }), nil
		})
}

// target is what cmd is about: --scope and --occurrence say it, or the
// user when a series needs it and bp may ask.
func (o *opened) target(ctx context.Context, cmd *cli.Command, e *api.CalendarsEventOutput) (*target, error) {
	loc := o.st.Locale
	scope := cmd.String(flagScope)
	if cmd.IsSet(flagScope) && !slices.Contains([]string{scopeOne, scopeFollowing, scopeAll}, scope) {
		return nil, app.UsageError{Err: loc.Errorf("--scope takes one, following or all")}
	}
	if e.Series != nil {
		return o.changedTarget(ctx, cmd, e, scope)
	}
	if deref(e.Recurrence) == "" {
		if cmd.IsSet(flagOccurrence) || (scope != "" && scope != scopeAll) {
			return nil, o.single(e)
		}
		return &target{event: e, scope: scopeAll, at: asOccurrence(e)}, nil
	}
	if scope == scopeAll && cmd.IsSet(flagOccurrence) {
		return nil, app.UsageError{Err: loc.Errorf("--occurrence goes with --scope one or following")}
	}
	if scope == "" && cmd.IsSet(flagOccurrence) {
		scope = scopeOne
	}
	if scope == "" {
		var err error
		if scope, err = o.askScope(ctx, e); err != nil {
			return nil, err
		}
	}
	if scope == scopeAll {
		return &target{event: e, scope: scope, at: asOccurrence(e)}, nil
	}
	occ, err := o.occurrence(ctx, cmd, e)
	if err != nil {
		return nil, err
	}
	return inSeries(e, scope, *occ), nil
}

// changedTarget is the target of an occurrence changed on its own, which
// has its own id: itself, unless the scope says more.
func (o *opened) changedTarget(
	ctx context.Context,
	cmd *cli.Command,
	e *api.CalendarsEventOutput,
	scope string,
) (*target, error) {
	if cmd.IsSet(flagOccurrence) {
		return nil, app.UsageError{
			Err: o.st.Locale.Errorf("%s is one occurrence already: leave --occurrence out", e.Id),
		}
	}
	if scope == "" || scope == scopeOne {
		return &target{event: e, scope: scopeOne, occurrence: e.RecurrenceId, at: asOccurrence(e)}, nil
	}
	series, err := o.event(ctx, e.Series.String())
	if err != nil {
		return nil, err
	}
	if scope == scopeAll {
		return &target{event: series, scope: scope, at: asOccurrence(series)}, nil
	}
	return inSeries(series, scope, asOccurrence(e)), nil
}

// inSeries is the target of an occurrence of series.
func inSeries(series *api.CalendarsEventOutput, scope string, occ api.CalendarsOccurrenceOutput) *target {
	t := &target{event: series, scope: scope, occurrence: occ.RecurrenceId, at: occ}
	if scope == scopeFollowing && occ.RecurrenceId != nil {
		// The new series starts as the old one went, not as this one was
		// changed.
		t.at.Start = *occ.RecurrenceId
		t.at.End = t.at.Start.Add(series.End.Sub(series.Start))
		t.at.AllDay = series.AllDay
	}
	return t
}

func (o *opened) single(e *api.CalendarsEventOutput) error {
	return app.UsageError{
		Err: o.st.Locale.Errorf("%s doesn't repeat: leave --occurrence and --scope out", title(o.st, e)),
	}
}

// askScope asks what of a series a change is about; a whole series is
// never the silent choice.
func (o *opened) askScope(ctx context.Context, e *api.CalendarsEventOutput) (string, error) {
	loc := o.st.Locale
	env, views := o.st.Printer.Views()
	if !views {
		return "", app.UsageError{
			Err: loc.Errorf("%s repeats: give --occurrence with a day, or --scope all", title(o.st, e)),
		}
	}
	return tui.Pick(
		ctx,
		env,
		loc.Get("%s repeats", title(o.st, e)),
		[]tui.Option[string]{ //nolint:wrapcheck // Aborted.
			{Label: loc.Get("One occurrence"), Value: scopeOne},
			{Label: loc.Get("One and those after it"), Value: scopeFollowing},
			{Label: loc.Get("All of them"), Value: scopeAll},
		},
	)
}

// occurrence is the one of the series e that --occurrence names, or that
// the user picks.
func (o *opened) occurrence(
	ctx context.Context,
	cmd *cli.Command,
	e *api.CalendarsEventOutput,
) (*api.CalendarsOccurrenceOutput, error) {
	loc := o.st.Locale
	if cmd.IsSet(flagOccurrence) {
		return o.named(ctx, e, cmd.String(flagOccurrence))
	}
	env, views := o.st.Printer.Views()
	if !views {
		return nil, app.UsageError{Err: loc.Errorf("give --occurrence, with the day of the one meant")}
	}
	next, err := o.next(ctx, e)
	if err != nil {
		return nil, err
	}
	if len(next) == 0 {
		return nil, o.none(e)
	}
	options := make([]tui.Option[int], 0, offered)
	for i := range min(len(next), offered) {
		options = append(options, tui.Option[int]{Label: agenda.When(loc, next[i]), Value: i})
	}
	i, err := tui.Pick(ctx, env, loc.Get("Which one?"), options)
	if err != nil {
		return nil, err //nolint:wrapcheck // Aborted.
	}
	return &next[i], nil
}

// named is the occurrence of e that text names: by its day, its day and
// time, or its original start (RFC 3339), which one moved keeps.
func (o *opened) named(
	ctx context.Context,
	e *api.CalendarsEventOutput,
	text string,
) (*api.CalendarsOccurrenceOutput, error) {
	loc := o.st.Locale
	if start, err := time.Parse(time.RFC3339, text); err == nil {
		list, errList := o.occurrences(ctx, e, when.Day(start.Local()).AddDate(0, 0, -aroundDays),
			when.Day(start.Local()).AddDate(0, 0, aroundDays))
		if errList != nil {
			return nil, errList
		}
		for i := range list {
			if original := list[i].RecurrenceId; original != nil && original.Equal(start) {
				return &list[i], nil
			}
		}
		return nil, o.none(e)
	}
	at, timed, err := when.Moment(text, time.Now())
	if err != nil {
		return nil, app.UsageError{
			Err: loc.Errorf("--occurrence takes a day, such as friday or 2026-12-24, with a time if needed"),
		}
	}
	list, err := o.occurrences(ctx, e, when.Day(at), when.Day(at).AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	list = slices.DeleteFunc(list, func(occ api.CalendarsOccurrenceOutput) bool {
		return timed && !occ.Start.Equal(at)
	})
	switch len(list) {
	case 0:
		return nil, o.none(e)
	case 1:
		return &list[0], nil
	}
	times := make([]string, len(list))
	for i := range list {
		// As the flag reads them.
		times[i] = list[i].Start.Local().Format("2006-01-02 15:04")
	}
	return nil, app.UsageError{
		Err: loc.Errorf("several occurrences that day: give the time too, one of %s", strings.Join(times, ", ")),
	}
}

func (o *opened) none(e *api.CalendarsEventOutput) error {
	return exitcode.New(exitcode.NotFound, o.st.Locale.Errorf("no such occurrence of %s", title(o.st, e)))
}

// next are the occurrences of e not over yet, within a year.
func (o *opened) next(ctx context.Context, e *api.CalendarsEventOutput) ([]api.CalendarsOccurrenceOutput, error) {
	today := when.Day(time.Now())
	list, err := o.occurrences(ctx, e, today, today.AddDate(0, 0, maxDays-1))
	return slices.DeleteFunc(list, func(occ api.CalendarsOccurrenceOutput) bool {
		return !occ.AllDay && !occ.End.After(time.Now())
	}), err
}

// occurrences are those of e between from and to, by start: read in its
// calendar, else among the user's invitations, whose calendar they may not
// see.
func (o *opened) occurrences(
	ctx context.Context,
	e *api.CalendarsEventOutput,
	from, to time.Time,
) ([]api.CalendarsOccurrenceOutput, error) {
	list, err := o.agenda.CalendarEvents(ctx, api.CalendarsCalendarOutput{Id: e.Calendar}, from, to)
	var found []api.CalendarsOccurrenceOutput
	for _, occ := range list {
		if of(occ.CalendarsOccurrenceOutput, e.Id) {
			found = append(found, occ.CalendarsOccurrenceOutput)
		}
	}
	if len(found) > 0 {
		return found, nil
	}
	invited, errInvited := o.invitations(ctx, from, to, "")
	if errInvited != nil {
		if err != nil {
			return nil, err
		}
		return nil, errInvited
	}
	return slices.DeleteFunc(invited, func(occ api.CalendarsOccurrenceOutput) bool { return !of(occ, e.Id) }), nil
}

// of tells an occurrence of the event or series id.
func of(occ api.CalendarsOccurrenceOutput, id uuid.UUID) bool {
	return occ.Event == id || deref(occ.Series) == id
}

// invitations are the occurrences the user is invited to between from and
// to, only those answered so when answer is not empty.
func (o *opened) invitations(
	ctx context.Context,
	from, to time.Time,
	answer string,
) ([]api.CalendarsOccurrenceOutput, error) {
	params := &api.CalendarsInvitationsGetParams{XBusypeopleWorkspace: o.r.Workspace(), From: from, To: to}
	if answer != "" {
		params.Answer = &answer
	}
	res, err := o.r.Client().CalendarsInvitationsGetWithResponse(ctx, params)
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return slices.DeleteFunc(res.JSON200.List, func(occ api.CalendarsOccurrenceOutput) bool {
		first, last := agenda.Days(occ)
		return !first.Before(to) || last.Before(from)
	}), nil
}
