package events

import (
	"strconv"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/when"
)

// The flags of the time of an event.
const (
	flagStart    = "start"
	flagEnd      = "end"
	flagDuration = "duration"
	flagAllDay   = "all-day"
)

// lasts is how long an event is when nothing says.
const lasts = time.Hour

// span is when an event is, in local time: for one of whole days, from the
// midnight of the first to the one after the last.
type span struct {
	start, end time.Time
	allDay     bool
}

// spanOf is when occ is.
func spanOf(occ api.CalendarsOccurrenceOutput) span {
	if occ.AllDay {
		first, last := agenda.Days(occ)
		return span{start: first, end: last.AddDate(0, 0, 1), allDay: true}
	}
	return span{start: occ.Start.Local(), end: occ.End.Local()}
}

// newSpan is when a new event is. A day without a time makes it last all
// day, unless its end or how long says otherwise.
func newSpan(st *app.State, cmd *cli.Command, now time.Time) (span, error) {
	loc := st.Locale
	start, timed, err := when.Moment(cmd.String(flagStart), now)
	if err != nil {
		return span{}, startError(st)
	}
	if timed {
		if cmd.Bool(flagAllDay) {
			return span{}, app.UsageError{Err: loc.Errorf("--all-day takes a --start without a time")}
		}
		start = start.Truncate(time.Minute)
		return ending(st, cmd, span{start: start, end: start.Add(lasts)}, now)
	}
	if cmd.IsSet(flagAllDay) && !cmd.Bool(flagAllDay) {
		return span{}, app.UsageError{Err: loc.Errorf("give --start a time, such as friday 14:00")}
	}
	return ending(st, cmd, span{start: start, end: start.AddDate(0, 0, 1), allDay: true}, now)
}

// change is s as the flags change it, keeping how long it lasts, and its
// time of day when --start only names a day.
func (s span) change(st *app.State, cmd *cli.Command, now time.Time) (span, error) {
	loc := st.Locale
	allDay := s.allDay
	if cmd.IsSet(flagAllDay) {
		allDay = cmd.Bool(flagAllDay)
	}
	next := span{start: s.start, allDay: allDay}
	if cmd.IsSet(flagStart) {
		start, timed, err := when.On(cmd.String(flagStart), s.start, now)
		switch {
		case err != nil:
			return s, startError(st)
		case allDay && timed:
			return s, app.UsageError{Err: loc.Errorf("it lasts all day: give --start a day only, or --all-day=false")}
		case !allDay && !timed && s.allDay:
			return s, app.UsageError{Err: loc.Errorf("give --start a time, such as friday 14:00")}
		case !allDay && !timed:
			start = clockOn(start, s.start)
		}
		next.start = start
		if timed {
			next.start = start.Truncate(time.Minute)
		}
	} else if s.allDay && !allDay {
		return s, app.UsageError{Err: loc.Errorf("give --start a time, such as friday 14:00")}
	}
	switch {
	case allDay:
		first := when.Day(s.start)
		last := when.Day(s.end.Add(-time.Nanosecond))
		if last.Before(first) {
			last = first
		}
		next.start = when.Day(next.start)
		next.end = next.start.AddDate(0, 0, daysBetween(first, last)+1)
	case s.allDay:
		next.end = next.start.Add(lasts)
	default:
		next.end = next.start.Add(s.end.Sub(s.start))
	}
	return ending(st, cmd, next, now)
}

// ending is s with the end --end or --duration gives.
func ending(st *app.State, cmd *cli.Command, s span, now time.Time) (span, error) {
	loc := st.Locale
	switch {
	case cmd.IsSet(flagEnd) && cmd.IsSet(flagDuration):
		return s, app.UsageError{Err: loc.Errorf("give --end or --duration, not both")}
	case cmd.IsSet(flagEnd):
		end, timed, err := when.On(cmd.String(flagEnd), s.start, now)
		switch {
		case err != nil:
			return s, app.UsageError{Err: loc.Errorf("--end takes a time, such as 11:30 or 2026-12-24 18:00")}
		case s.allDay && timed:
			return s, app.UsageError{Err: loc.Errorf("it lasts all day: give --end its last day, or --start a time")}
		case s.allDay:
			end = end.AddDate(0, 0, 1)
		case !timed:
			return s, app.UsageError{Err: loc.Errorf("give --end a time, such as 11:30 or friday 18:00")}
		}
		s.end = end
	case cmd.IsSet(flagDuration):
		length, days, err := duration(cmd.String(flagDuration))
		switch {
		case err != nil:
			return s, app.UsageError{Err: loc.Errorf("--duration takes a time, such as 45m, 1h30m or 2d")}
		case s.allDay && length > 0:
			return s, app.UsageError{
				Err: loc.Errorf("it lasts all day: give --duration days, such as 2d, or --start a time"),
			}
		}
		s.end = s.start.AddDate(0, 0, days).Add(length)
	}
	if !s.end.After(s.start) {
		return s, app.UsageError{Err: loc.Errorf("it would end before it starts")}
	}
	return s, nil
}

// times are the start and the end the server takes: those of whole days at
// midnight UTC.
func (s span) times() (time.Time, time.Time) {
	if !s.allDay {
		return s.start.UTC(), s.end.UTC()
	}
	utc := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return utc(s.start), utc(s.end)
}

// duration reads how long: 45m, 1h30m, or whole days, 2d or 1w.
func duration(text string) (time.Duration, int, error) {
	if n := len(text) - 1; n > 0 && (text[n] == 'd' || text[n] == 'w') {
		days, err := strconv.Atoi(text[:n])
		if err != nil || days < 1 || days > maxDays {
			return 0, 0, when.ErrInvalid
		}
		if text[n] == 'w' {
			days *= 7
		}
		return 0, days, nil
	}
	d, err := time.ParseDuration(text)
	if err != nil || d < time.Minute {
		return 0, 0, when.ErrInvalid
	}
	return d, 0, nil
}

func startError(st *app.State) error {
	return app.UsageError{
		Err: st.Locale.Errorf("--start takes a day and time, such as tomorrow 14:00 or 2026-12-24 09:00"),
	}
}

// clockOn is day at the time of day of t.
func clockOn(day, t time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), t.Second(), 0, day.Location())
}

// daysBetween counts the days from a midnight to another, 23 to 25 hours
// each.
func daysBetween(from, to time.Time) int {
	const day = 24 * time.Hour
	return int((to.Sub(from) + day/2) / day)
}
