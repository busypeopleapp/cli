package events

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/mail"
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
	"busypeople.tech/cli/internal/richtext"
	"busypeople.tech/cli/internal/when"
)

// The flags of an event.
const (
	flagCalendar       = "calendar"
	flagTitle          = "title"
	flagRepeat         = "repeat"
	flagAttendee       = "attendee"
	flagRemoveAttendee = "remove-attendee"
	flagLocation       = "location"
	flagCall           = "call"
	flagBusy           = "busy"
	flagPrivate        = "private"
	flagStatus         = "status"
)

// The words of --repeat.
const (
	repeatNone     = "none"
	repeatDaily    = "daily"
	repeatWeekdays = "weekdays"
	repeatWeekly   = "weekly"
	repeatMonthly  = "monthly"
	repeatYearly   = "yearly"
)

func createCommand(st *app.State) *cli.Command {
	loc := st.Locale
	spec := fieldSpec(st)
	spec.Flags[flagCalendar] = refs.CompleteCalendars(st)
	return complete.Set(&cli.Command{
		Name:      "create",
		Aliases:   []string{"add", "new"},
		Usage:     loc.Get("Create an event, and invite people"),
		ArgsUsage: loc.Get("<title>"),
		Description: loc.Get(
			"--start is required; it lasts an hour without --end or --duration. A day without a time makes an event of the whole day. Those invited get an email.",
		),
		Flags: append([]cli.Flag{
			&cli.StringFlag{Name: flagCalendar, Usage: loc.Get("adds it to this `calendar`, my default one otherwise")},
			&cli.StringSliceFlag{
				Name:  flagAttendee,
				Usage: loc.Get("invites this `person`, a member or any email address; repeated for several"),
			},
		}, fieldFlags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd, createFields(st)...)
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return usage(st, cmd)
			}
			if !cmd.IsSet(flagStart) {
				return app.UsageError{Err: loc.Errorf("give --start, such as tomorrow 14:00")}
			}
			return create(ctx, st, cmd, args[0])
		},
	}, spec)
}

// createFields are what bp events create asks for.
func createFields(st *app.State) []app.Field {
	loc := st.Locale
	return []app.Field{
		{Title: loc.Get("Title"), Required: true},
		{Title: loc.Get("Calendar"), Flag: flagCalendar, Complete: refs.CompleteCalendars(st)},
		{
			Title: loc.Get("Starts (tomorrow 14:00, 2026-12-24 09:00; a day alone: all day)"), Flag: flagStart,
			Required: true, Check: func(text string) error {
				if _, _, err := when.Moment(text, time.Now()); err != nil {
					return startError(st)
				}
				return nil
			},
		},
		{
			Title: loc.Get("Lasts (45m, 1h30m, 2d; optional)"), Flag: flagDuration, Check: func(text string) error {
				if _, _, err := duration(text); err != nil && text != "" {
					return loc.Errorf("--duration takes a time, such as 45m, 1h30m or 2d")
				}
				return nil
			},
		},
		{Title: loc.Get("Where (optional)"), Flag: flagLocation},
		{Title: loc.Get("People to invite, separated by commas (optional)"), Flag: flagAttendee},
	}
}

func create(ctx context.Context, st *app.State, cmd *cli.Command, name string) error {
	loc := st.Locale
	s, err := newSpan(st, cmd, time.Now())
	if err != nil {
		return err
	}
	status, err := statusOf(st, cmd)
	if err != nil {
		return err
	}
	if s.allDay && cmd.Bool(flagCall) {
		return app.UsageError{Err: loc.Errorf("an event of the whole day has no call: give --start a time")}
	}
	text, hasText, err := richtext.Read(ctx, st, cmd, "")
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	ref := refs.DefaultCalendar
	if cmd.IsSet(flagCalendar) {
		ref = cmd.String(flagCalendar)
	}
	c, err := o.r.Calendar(ctx, ref)
	if err != nil {
		return err
	}
	invited, err := o.people(ctx, cmd.StringSlice(flagAttendee))
	if err != nil {
		return err
	}
	start, end := s.times()
	body := api.CalendarsPostEventInput{
		Title: name, Start: &start, End: &end, AllDay: &s.allDay, TimeZone: new(zone(st)),
		Location: optional(cmd, flagLocation), Busy: boolean(cmd, flagBusy), Private: boolean(cmd, flagPrivate),
		CallEnabled: boolean(cmd, flagCall),
	}
	if hasText {
		body.Description = &text
	}
	if status != "" {
		body.Status = new(api.CalendarsPostEventInputStatus(status))
	}
	if cmd.IsSet(flagRepeat) {
		body.Recurrence = new(rule(cmd.String(flagRepeat), s.start))
	}
	if len(invited.members) > 0 {
		body.Attendees = &invited.members
	}
	if len(invited.emails) > 0 {
		body.ExternalAttendees = new(external(invited.emails))
	}
	res, err := o.r.Client().CalendarsIdEventsPostWithResponse(ctx, c.Id,
		&api.CalendarsIdEventsPostParams{XBusypeopleWorkspace: o.r.Workspace()}, body)
	if err != nil {
		return o.r.APIError(err)
	}
	e := res.JSON201
	return st.Printer.Message(e, loc.Get("%s created in %s: %s (%s)", title(st, e), o.r.CalendarName(*c),
		agenda.When(loc, asOccurrence(e)), e.Id))
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	spec := fieldSpec(st)
	maps.Copy(spec.Flags, eventSpec(st).Flags)
	spec.Args = []complete.Func{agenda.CompleteEvents(st)}
	spec.Flags[flagRemoveAttendee] = refs.CompleteMembers(st)
	return complete.Set(onEvent(st, &cli.Command{
		Name:    "update",
		Aliases: []string{"edit"},
		Usage:   loc.Get("Change an event, or one or more occurrences of it"),
		Description: loc.Get(
			"Only the flags given change; an empty text clears it. --start with a time alone keeps the day, with a day alone keeps the time; the event keeps how long it lasts. Of an event that repeats, --occurrence changes one, --scope all the whole: new times or another repeat then forget the occurrences changed or deleted on their own. Those invited get an email, and are asked again when the time changes.",
		),
		Flags: append([]cli.Flag{
			occurrenceFlag(loc.Get("changes the occurrence of this `day`: friday, 2026-12-24, 2026-12-24 09:00")),
			scopeFlag(st),
			&cli.StringFlag{Name: flagTitle, Usage: loc.Get("its new `title`")},
			&cli.StringSliceFlag{
				Name:  flagAttendee,
				Usage: loc.Get("invites this `person` too, a member or any email address; repeated for several"),
			},
			&cli.StringSliceFlag{
				Name:  flagRemoveAttendee,
				Usage: loc.Get("no longer invites this `person`; repeated for several"),
			},
		}, fieldFlags(st)...),
	}, 1, update), spec)
}

func update(ctx context.Context, cmd *cli.Command, o *opened, e *api.CalendarsEventOutput, _ []string) error {
	loc := o.st.Locale
	if !given(cmd, flagTitle, flagStart, flagEnd, flagDuration, flagAllDay, flagRepeat, flagAttendee,
		flagRemoveAttendee, flagLocation, flagCall, flagBusy, flagPrivate, flagStatus) && !richtext.Given(cmd) {
		return app.UsageError{Err: loc.Errorf("nothing to change: give one of the flags of bp events update --help")}
	}
	t, err := o.target(ctx, cmd, e)
	if err != nil {
		return err
	}
	body, err := o.changes(ctx, cmd, t)
	if err != nil {
		return err
	}
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to write the change: %w", err)
	}
	res, err := o.r.Client().CalendarsEventsIdPatchWithBodyWithResponse(ctx, t.event.Id,
		&api.CalendarsEventsIdPatchParams{
			XBusypeopleWorkspace: o.r.Workspace(), Scope: new(api.CalendarsEventsIdPatchParamsScope(t.scope)),
			Occurrence: t.occurrence,
		}, "application/json", bytes.NewReader(data))
	if err != nil {
		return o.r.APIError(err)
	}
	changed := res.JSON200
	return o.st.Printer.Message(changed, loc.Get("%s changed: %s (%s)", title(o.st, changed),
		agenda.When(loc, asOccurrence(changed)), changed.Id))
}

// changes are the fields the flags change, and those only: the server
// takes a missing one as unchanged.
func (o *opened) changes(ctx context.Context, cmd *cli.Command, t *target) (map[string]any, error) {
	body := map[string]any{}
	for name, flag := range map[string]string{"title": flagTitle, "location": flagLocation} {
		if cmd.IsSet(flag) {
			body[name] = cmd.String(flag)
		}
	}
	for name, flag := range map[string]string{"call_enabled": flagCall, "busy": flagBusy, "private": flagPrivate} {
		if cmd.IsSet(flag) {
			body[name] = cmd.Bool(flag)
		}
	}
	status, err := statusOf(o.st, cmd)
	if err != nil {
		return nil, err
	}
	if status != "" {
		body["status"] = status
	}
	if err = o.reschedule(cmd, t, body); err != nil {
		return nil, err
	}
	text, hasText, err := richtext.Read(ctx, o.st, cmd, t.event.Description)
	if err != nil {
		return nil, err
	}
	if hasText {
		body["description"] = text
	}
	return body, o.invite(ctx, cmd, t, body)
}

// reschedule puts in body when the target is and how it repeats, as the
// flags change them.
func (o *opened) reschedule(cmd *cli.Command, t *target, body map[string]any) error {
	loc := o.st.Locale
	s := spanOf(t.at)
	if given(cmd, flagStart, flagEnd, flagDuration, flagAllDay) {
		var err error
		if s, err = s.change(o.st, cmd, time.Now()); err != nil {
			return err
		}
		body["start"], body["end"] = s.times()
		body["all_day"] = s.allDay
		if t.at.AllDay && !s.allDay {
			body["time_zone"] = zone(o.st) // One of whole days has none.
		}
	}
	if s.allDay && cmd.Bool(flagCall) {
		return app.UsageError{Err: loc.Errorf("an event of the whole day has no call: give --start a time")}
	}
	if s.allDay && !t.at.AllDay && t.event.CallEnabled && t.scope != scopeOne {
		body["call_enabled"] = false
	}
	if cmd.IsSet(flagRepeat) {
		if t.scope == scopeOne {
			return app.UsageError{
				Err: loc.Errorf("--repeat is for the whole event: give --scope following or all"),
			}
		}
		body["recurrence"] = rule(cmd.String(flagRepeat), s.start)
		if deref(t.event.Recurrence) == "" && !s.allDay {
			body["time_zone"] = zone(o.st)
		}
	}
	return nil
}

// invite puts in body who is invited once --attendee and --remove-attendee
// are done: the server takes the whole list.
func (o *opened) invite(ctx context.Context, cmd *cli.Command, t *target, body map[string]any) error {
	loc := o.st.Locale
	if !given(cmd, flagAttendee, flagRemoveAttendee) {
		return nil
	}
	if t.scope != scopeAll {
		return app.UsageError{Err: loc.Errorf("people are invited to the whole event: give --scope all")}
	}
	if deref(t.event.CreatedBy) != o.me(ctx) {
		return exitcode.New(
			exitcode.Forbidden,
			loc.Errorf("only its organizer invites people to %s", title(o.st, t.event)),
		)
	}
	added, err := o.people(ctx, cmd.StringSlice(flagAttendee))
	if err != nil {
		return err
	}
	removed, err := o.people(ctx, cmd.StringSlice(flagRemoveAttendee))
	if err != nil {
		return err
	}
	var now people
	for _, a := range deref(t.event.Attendees) {
		now.members = append(now.members, a.User)
	}
	for _, a := range deref(t.event.ExternalAttendees) {
		now.emails = append(now.emails, strings.ToLower(a.Email))
	}
	for _, id := range removed.members {
		if !slices.Contains(now.members, id) {
			return exitcode.New(exitcode.NotFound, loc.Errorf("%s is not invited", id))
		}
	}
	for _, email := range removed.emails {
		if !slices.Contains(now.emails, email) {
			return exitcode.New(exitcode.NotFound, loc.Errorf("%s is not invited", email))
		}
	}
	if len(added.members)+len(removed.members) > 0 {
		body["attendees"] = merge(now.members, added.members, removed.members)
	}
	if len(added.emails)+len(removed.emails) > 0 {
		body["external_attendees"] = external(merge(now.emails, added.emails, removed.emails))
	}
	return nil
}

func deleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(onEvent(st, &cli.Command{
		Name:    "delete",
		Aliases: []string{"rm"},
		Usage:   loc.Get("Delete an event, or one or more occurrences of it"),
		Description: loc.Get(
			"Those invited get an email. To take an invitation out of my calendar, bp events answer --remove. Asks first (--yes in scripts).",
		),
		Flags: []cli.Flag{
			occurrenceFlag(loc.Get("deletes the occurrence of this `day`: friday, 2026-12-24, 2026-12-24 09:00")),
			scopeFlag(st),
		},
	}, 1, func(ctx context.Context, cmd *cli.Command, o *opened, e *api.CalendarsEventOutput, _ []string) error {
		t, err := o.target(ctx, cmd, e)
		if err != nil {
			return err
		}
		name, at := title(st, t.event), agenda.When(loc, t.at)
		var question, done string
		switch {
		case t.scope == scopeOne:
			question = loc.Get("Delete the occurrence of %s on %s?", name, at)
			done = loc.Get("the occurrence of %s on %s is deleted", name, at)
		case t.scope == scopeFollowing:
			question = loc.Get("Delete the occurrence of %s on %s, and all those after it?", name, at)
			done = loc.Get("%s deleted from %s on", name, at)
		case deref(t.event.Recurrence) != "":
			question = loc.Get("Delete all the occurrences of %s, past ones included?", name)
			done = loc.Get("%s deleted, all its occurrences", name)
		default:
			question = loc.Get("Delete %s, %s?", name, at)
			done = loc.Get("%s deleted", name)
		}
		if err = st.Confirm(ctx, question); err != nil {
			return err
		}
		if _, err = o.r.Client().
			CalendarsEventsIdDeleteWithResponse(ctx, t.event.Id, &api.CalendarsEventsIdDeleteParams{
				XBusypeopleWorkspace: o.r.Workspace(), Scope: new(api.CalendarsEventsIdDeleteParamsScope(t.scope)),
				Occurrence: t.occurrence,
			}); err != nil {
			return o.r.APIError(err)
		}
		return st.Printer.Message(t.event, done)
	}), eventSpec(st))
}

// fieldFlags are the flags create and update share.
func fieldFlags(st *app.State) []cli.Flag {
	loc := st.Locale
	return append([]cli.Flag{
		&cli.StringFlag{
			Name:  flagStart,
			Usage: loc.Get("starts at this `moment`: tomorrow 14:00, friday, 2026-12-24 09:00, in 2h"),
		},
		&cli.StringFlag{
			Name:  flagEnd,
			Usage: loc.Get("ends at this `moment`: 15:30, friday 18:00; the last day of one of whole days"),
		},
		&cli.StringFlag{Name: flagDuration, Usage: loc.Get("lasts this `long`, in place of --end: 45m, 1h30m, 2d")},
		&cli.BoolFlag{Name: flagAllDay, Usage: loc.Get("lasts whole days (=false: has hours)")},
		&cli.StringFlag{
			Name: flagRepeat,
			Usage: loc.Get(
				"repeats by this `rule`: daily, weekdays, weekly, monthly, yearly, none, or an RFC 5545 one (FREQ=WEEKLY;BYDAY=MO,WE;COUNT=10)",
			),
		},
		&cli.StringFlag{Name: flagLocation, Usage: loc.Get("takes place `there`")},
		&cli.BoolFlag{Name: flagCall, Usage: loc.Get("has a call, joined in the apps (=false: none)")},
		&cli.BoolFlag{
			Name:  flagBusy,
			Usage: loc.Get("makes me busy, as events with hours do by default (=false: I stay free)"),
		},
		&cli.BoolFlag{Name: flagPrivate, Usage: loc.Get("shows others only when I am busy (=false: what it says too)")},
		&cli.StringFlag{Name: flagStatus, Usage: loc.Get("is in this `state`: confirmed, tentative or cancelled")},
	}, richtext.Flags(st)...)
}

func fieldSpec(st *app.State) complete.Spec {
	return complete.Spec{Flags: map[string]complete.Func{
		flagRepeat: complete.Words(
			repeatDaily,
			repeatWeekdays,
			repeatWeekly,
			repeatMonthly,
			repeatYearly,
			repeatNone,
		),
		flagStatus:   complete.Words(statuses...),
		flagAttendee: refs.CompleteMembers(st),
	}}
}

// statuses are the server's.
var statuses = []string{
	string(api.CalendarsPatchEventInputStatusConfirmed), string(api.CalendarsPatchEventInputStatusTentative),
	string(api.CalendarsPatchEventInputStatusCancelled),
}

func statusOf(st *app.State, cmd *cli.Command) (string, error) {
	status := cmd.String(flagStatus)
	if cmd.IsSet(flagStatus) && !slices.Contains(statuses, status) {
		return "", app.UsageError{Err: st.Locale.Errorf("--status takes confirmed, tentative or cancelled")}
	}
	return status, nil
}

// rule is the repeat rule text names, for an event starting at start;
// empty for none.
func rule(text string, start time.Time) string {
	switch strings.ToLower(text) {
	case repeatNone:
		return ""
	case repeatDaily:
		return "FREQ=DAILY"
	case repeatWeekdays:
		return "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
	case repeatWeekly:
		return "FREQ=WEEKLY;BYDAY=" + agenda.WeekdayCode(start.Weekday())
	case repeatMonthly:
		return fmt.Sprintf("FREQ=MONTHLY;BYMONTHDAY=%d", start.Day())
	case repeatYearly:
		return "FREQ=YEARLY"
	default:
		return text
	}
}

// people are members, and the emails of others.
type people struct {
	members []uuid.UUID
	emails  []string
}

// people reads who names give: members, else email addresses.
func (o *opened) people(ctx context.Context, names []string) (people, error) {
	var p people
	for _, name := range names {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		m, err := o.r.Member(ctx, name)
		if err == nil {
			p.members = append(p.members, m.ID)
			continue
		}
		coded, ok := errors.AsType[*exitcode.Error](err)
		if !ok || coded.Code != exitcode.NotFound {
			return p, err
		}
		address, errAddress := mail.ParseAddress(name)
		if errAddress != nil || address.Address != name {
			return p, err
		}
		p.emails = append(p.emails, strings.ToLower(name))
	}
	return p, nil
}

// merge is now with added and without removed, each once.
func merge[T comparable](now, added, removed []T) []T {
	list := []T{}
	for _, v := range slices.Concat(now, added) {
		if !slices.Contains(list, v) && !slices.Contains(removed, v) {
			list = append(list, v)
		}
	}
	return list
}

func external(emails []string) []api.CalendarsExternalAttendeeInput {
	list := make([]api.CalendarsExternalAttendeeInput, len(emails))
	for i, email := range emails {
		list[i].Email = email
	}
	return list
}

func optional(cmd *cli.Command, flag string) *string {
	if !cmd.IsSet(flag) {
		return nil
	}
	return new(cmd.String(flag))
}

func boolean(cmd *cli.Command, flag string) *bool {
	if !cmd.IsSet(flag) {
		return nil
	}
	return new(cmd.Bool(flag))
}
