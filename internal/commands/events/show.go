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
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(onEvent(st, &cli.Command{
		Name:  verbShow,
		Usage: loc.Get("Show an event, who is invited and their answers"),
		Description: loc.Get(
			"One that repeats shows its first occurrence and the next one; --occurrence shows another.",
		),
		Flags: []cli.Flag{
			occurrenceFlag(loc.Get("the occurrence of this `day`: friday, 2026-12-24, 2026-12-24 09:00")),
			refs.WebFlag(st),
		},
	}, 1, func(ctx context.Context, cmd *cli.Command, o *opened, e *api.CalendarsEventOutput, _ []string) error {
		if cmd.Bool(refs.FlagWeb) {
			return refs.Browse(st, o.r.EventLink(e.Id, e.Calendar), false)
		}
		if !cmd.IsSet(flagOccurrence) {
			fields, err := o.fields(ctx, e, asOccurrence(e))
			if err != nil {
				return err
			}
			return st.Printer.Object(e, fields)
		}
		if deref(e.Recurrence) == "" {
			return o.single(e)
		}
		occ, err := o.named(ctx, e, cmd.String(flagOccurrence))
		if err != nil {
			return err
		}
		shown := *e
		if occ.Event != e.Id { // Changed on its own: it says other things.
			changed, errChanged := o.event(ctx, occ.Event.String())
			if errChanged != nil {
				return errChanged
			}
			shown = *changed
			shown.Attendees, shown.ExternalAttendees = e.Attendees, e.ExternalAttendees
			shown.OccurrenceAnswers = e.OccurrenceAnswers
		}
		fields, err := o.fields(ctx, &shown, *occ)
		if err != nil {
			return err
		}
		return st.Printer.Object(occ, fields)
	}), eventSpec(st))
}

// fields are what the event e shows, at the time of occ.
func (o *opened) fields(
	ctx context.Context,
	e *api.CalendarsEventOutput,
	occ api.CalendarsOccurrenceOutput,
) ([]output.Field, error) {
	loc := o.st.Locale
	fields := []output.Field{
		{Label: loc.Get("Id"), Value: e.Id.String()},
		{Label: loc.Get("Title"), Value: title(o.st, e)},
		{Label: loc.Get("When"), Value: agenda.When(loc, occ)},
	}
	add := func(label, text string) {
		if text != "" {
			fields = append(fields, output.Field{Label: label, Value: text})
		}
	}
	if rule := deref(e.Recurrence); rule != "" {
		add(loc.Get("Repeats"), agenda.Repeats(loc, rule))
	}
	if deref(e.Recurrence) != "" && occ.RecurrenceId == nil {
		next, err := o.next(ctx, e)
		if err != nil {
			return nil, err
		}
		if len(next) > 0 {
			add(loc.Get("Next"), agenda.When(loc, next[0]))
		}
	}
	add(loc.Get("Calendar"), o.calendarName(ctx, e.Calendar))
	add(loc.Get("Where"), strings.Join(strings.Fields(agenda.Clean(e.Location)), " "))
	attendees := answersTo(e, occ.RecurrenceId)
	occ.Answer = nil
	add(loc.Get("State"), agenda.State(loc, occ))
	me := o.me(ctx)
	for _, a := range attendees {
		if a.User == me {
			add(loc.Get("My answer"), agenda.Answer(loc, string(a.Answer)))
		}
	}
	ids := make([]uuid.UUID, 0, len(attendees)+1)
	for _, a := range attendees {
		ids = append(ids, a.User)
	}
	if e.CreatedBy != nil {
		ids = append(ids, *e.CreatedBy)
	}
	// Without their names, people show as their ids.
	names, _ := o.r.MemberNames(ctx, nil, ids...)
	if e.CreatedBy != nil {
		add(loc.Get("Organizer"), agenda.Person(names, *e.CreatedBy))
	}
	add(loc.Get("Invited"), strings.Join(agenda.Invited(loc, names, &attendees, e.ExternalAttendees), "\n"))
	if e.CallEnabled {
		add(loc.Get("Call"), loc.Get("yes, joined in the apps"))
	}
	if !e.Busy {
		add(loc.Get("Busy"), loc.Get("no"))
	}
	if e.Private {
		add(loc.Get("Private"), loc.Get("yes"))
	}
	add(loc.Get("Description"), strings.TrimSpace(agenda.Clean(e.Description)))
	return fields, nil
}

// calendarName names a calendar, by its id when the user can't see it.
func (o *opened) calendarName(ctx context.Context, id uuid.UUID) string {
	c, err := o.r.Calendar(ctx, id.String())
	if err != nil {
		return id.String()
	}
	return o.r.CalendarName(*c)
}

// answersTo are the members invited to e with their answers, those to the
// occurrence first starting at original when they gave one.
func answersTo(e *api.CalendarsEventOutput, original *time.Time) []api.CalendarsAttendeeOutput {
	list := slices.Clone(deref(e.Attendees))
	if original == nil {
		return list
	}
	for _, a := range deref(e.OccurrenceAnswers) {
		if !a.Occurrence.Equal(*original) {
			continue
		}
		for i := range list {
			if list[i].User == a.User {
				list[i].Answer, list[i].Comment = api.CalendarsAttendeeOutputAnswer(a.Answer), a.Comment
			}
		}
	}
	return list
}
