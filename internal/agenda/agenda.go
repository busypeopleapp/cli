// Package agenda reads the events of the user's calendars over a day, a
// week or a month, says when they are, and shows them full screen.
package agenda

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/when"
)

// atOnce is how many calendars are read at the same time.
const atOnce = 4

// clockFormat is a time of day.
const clockFormat = "15:04"

// Client reads the calendars of a workspace.
type Client struct {
	St *app.State
	WS *session.Workspace
	R  *refs.Resolver
}

// Event is an event, or an occurrence of one that repeats, with the
// calendar it was read from.
type Event struct {
	api.CalendarsOccurrenceOutput

	CalendarName string `json:"calendar_name"`
	// Color is the calendar's, as the user chose it; empty without one.
	Color string `json:"-"`
}

// Events reads the events between from and to (local midnights) of the
// calendars the user shows, by day then by time. An event in several of
// them comes once, with what it says the most of.
func (c Client) Events(ctx context.Context, from, to time.Time) ([]Event, error) {
	calendars, err := c.R.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	calendars = slices.DeleteFunc(calendars, func(cal api.CalendarsCalendarOutput) bool { return cal.Hidden })
	lists := make([][]Event, len(calendars))
	errs := make([]error, len(calendars))
	slots := make(chan struct{}, atOnce)
	var wg sync.WaitGroup
	for i, cal := range calendars {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			lists[i], errs[i] = c.CalendarEvents(ctx, cal, from, to)
		})
	}
	wg.Wait()
	for _, err = range errs {
		if err != nil {
			return nil, err
		}
	}
	return sorted(once(slices.Concat(lists...))), nil
}

// CalendarEvents reads the events of one calendar between from and to (local
// midnights), by start.
func (c Client) CalendarEvents(
	ctx context.Context,
	cal api.CalendarsCalendarOutput,
	from, to time.Time,
) ([]Event, error) {
	res, err := c.R.Client().CalendarsIdEventsGetWithResponse(ctx, cal.Id,
		&api.CalendarsIdEventsGetParams{XBusypeopleWorkspace: c.R.Workspace(), From: from, To: to})
	if err != nil {
		return nil, c.R.APIError(err)
	}
	color := cmp.Or(value(cal.PrefColor), value(cal.Color))
	list := make([]Event, 0, len(res.JSON200.List))
	for _, e := range res.JSON200.List {
		// The day of an all-day event is not a local one: the server also
		// gives those of the day before or after.
		if first, last := Days(e); !first.Before(to) || last.Before(from) {
			continue
		}
		list = append(list, Event{CalendarsOccurrenceOutput: e, CalendarName: c.R.CalendarName(cal), Color: color})
	}
	return list, nil
}

// Days are the first and the last day of e, as local midnights. The days
// of an all-day event are the same everywhere.
func Days(e api.CalendarsOccurrenceOutput) (time.Time, time.Time) {
	if e.AllDay {
		first, last := e.Start.UTC(), e.End.UTC().AddDate(0, 0, -1)
		if last.Before(first) {
			last = first
		}
		return localDay(first), localDay(last)
	}
	start, end := e.Start.Local(), e.End.Local()
	if end.After(start) {
		end = end.Add(-time.Nanosecond) // Until midnight is not the next day.
	}
	return when.Day(start), when.Day(end)
}

// When says the day and hours of e, in local time.
func When(loc i18n.Locale, e api.CalendarsOccurrenceOutput) string {
	first, last := Days(e)
	start, end := e.Start.Local(), e.End.Local()
	switch {
	case e.AllDay && first.Equal(last):
		return loc.Get("%s, all day", first.Format(time.DateOnly))
	case e.AllDay:
		return fmt.Sprintf("%s – %s", first.Format(time.DateOnly), last.Format(time.DateOnly))
	case first.Equal(last):
		return fmt.Sprintf("%s %s–%s", first.Format(time.DateOnly), start.Format(clockFormat), end.Format(clockFormat))
	default:
		return fmt.Sprintf("%s %s – %s %s", start.Format(time.DateOnly), start.Format(clockFormat),
			end.Format(time.DateOnly), end.Format(clockFormat))
	}
}

// Title is the title of e, or busy when its details are hidden.
func Title(loc i18n.Locale, e api.CalendarsOccurrenceOutput) string {
	if e.Details == nil || e.Details.Masked || strings.TrimSpace(e.Details.Title) == "" {
		return loc.Get("busy")
	}
	return oneLine(e.Details.Title)
}

// Place is where e takes place, empty when it doesn't say.
func Place(e api.CalendarsOccurrenceOutput) string {
	if e.Details == nil {
		return ""
	}
	return oneLine(e.Details.Location)
}

// State says what sets e apart: cancelled, tentative, or the user's answer
// to an invitation; empty otherwise.
func State(loc i18n.Locale, e api.CalendarsOccurrenceOutput) string {
	if e.Status == api.CalendarsOccurrenceOutputStatusCancelled {
		return loc.Get("cancelled")
	}
	if e.Answer != nil {
		return Answer(loc, *e.Answer)
	}
	if e.Status == api.CalendarsOccurrenceOutputStatusTentative {
		return loc.Get("tentative")
	}
	return ""
}

// Answer says an answer to an invitation.
func Answer(loc i18n.Locale, answer string) string {
	switch api.CalendarsAttendeeOutputAnswer(answer) {
	case api.CalendarsAttendeeOutputAnswerAccepted:
		return loc.Get("accepted")
	case api.CalendarsAttendeeOutputAnswerDeclined:
		return loc.Get("declined")
	case api.CalendarsAttendeeOutputAnswerTentative:
		return loc.Get("maybe")
	case api.CalendarsAttendeeOutputAnswerNeedsAction:
		return loc.Get("to answer")
	default:
		return answer
	}
}

// once keeps one of the events there several times: an invitation is in
// the user's calendar and in the organizer's.
func once(list []Event) []Event {
	type key struct {
		event uuid.UUID
		start int64
	}
	at := map[key]int{}
	kept := list[:0]
	for _, e := range list {
		k := key{e.Event, e.Start.Unix()}
		i, twice := at[k]
		switch {
		case !twice:
			at[k] = len(kept)
			kept = append(kept, e)
		case says(e) > says(kept[i]):
			kept[i] = e
		}
	}
	return kept
}

// says ranks what an event tells: the user's answer, its details, or that
// they are busy only.
func says(e Event) int {
	switch {
	case e.Answer != nil:
		return 2
	case e.Details != nil && !e.Details.Masked:
		return 1
	default:
		return 0
	}
}

// sorted orders events by day, those of the whole day first.
func sorted(list []Event) []Event {
	slices.SortStableFunc(list, func(a, b Event) int {
		dayA, _ := Days(a.CalendarsOccurrenceOutput)
		dayB, _ := Days(b.CalendarsOccurrenceOutput)
		if c := dayA.Compare(dayB); c != 0 {
			return c
		}
		if a.AllDay != b.AllDay {
			if a.AllDay {
				return -1
			}
			return 1
		}
		return a.Start.Compare(b.Start)
	})
	return list
}

func localDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(Clean(text)), " ")
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
