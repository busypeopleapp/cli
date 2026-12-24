package agenda

import (
	"fmt"
	"time"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/when"
)

// weekDays is the days of a week, which starts on Monday.
const weekDays = 7

// Span is how long the agenda shows at once.
type Span int

// The spans.
const (
	Week Span = iota
	Day
	Month
)

// Range is the span around day: its first day, and the day after its last.
func (s Span) Range(day time.Time) (time.Time, time.Time) {
	day = when.Day(day)
	switch s {
	case Day:
		return day, day.AddDate(0, 0, 1)
	case Month:
		first := day.AddDate(0, 0, 1-day.Day())
		return first, first.AddDate(0, 1, 0)
	case Week:
		first := day.AddDate(0, 0, -((int(day.Weekday()) + weekDays - 1) % weekDays))
		return first, first.AddDate(0, 0, weekDays)
	}
	return day, day
}

// Move is day, n spans later (before when negative): the same day of the
// month, or its last one in a shorter month.
func (s Span) Move(day time.Time, n int) time.Time {
	switch s {
	case Day:
		return day.AddDate(0, 0, n)
	case Month:
		first, _ := Month.Range(day)
		first = first.AddDate(0, n, 0)
		_, next := Month.Range(first)
		return first.AddDate(0, 0, min(day.Day(), next.AddDate(0, 0, -1).Day())-1)
	case Week:
		return day.AddDate(0, 0, n*weekDays)
	}
	return day
}

// Name says which span it is around day.
func (s Span) Name(loc i18n.Locale, day time.Time) string {
	from, to := s.Range(day)
	switch s {
	case Day:
		return fmt.Sprintf("%s %s", weekday(loc, from), from.Format(time.DateOnly))
	case Month:
		return fmt.Sprintf("%s %d", monthName(loc, from.Month()), from.Year())
	case Week:
		_, week := from.ISOWeek()
		return loc.Get("Week %d, %s – %s", week, from.Format(time.DateOnly), to.AddDate(0, 0, -1).Format(time.DateOnly))
	}
	return ""
}

func weekday(loc i18n.Locale, day time.Time) string {
	switch day.Weekday() {
	case time.Monday:
		return loc.Get("Mon")
	case time.Tuesday:
		return loc.Get("Tue")
	case time.Wednesday:
		return loc.Get("Wed")
	case time.Thursday:
		return loc.Get("Thu")
	case time.Friday:
		return loc.Get("Fri")
	case time.Saturday:
		return loc.Get("Sat")
	case time.Sunday:
		return loc.Get("Sun")
	}
	return ""
}

func monthName(loc i18n.Locale, m time.Month) string {
	return [...]string{
		loc.Get("January"), loc.Get("February"), loc.Get("March"), loc.Get("April"), loc.GetC("month", "May"),
		loc.Get("June"), loc.Get("July"), loc.Get("August"), loc.Get("September"), loc.Get("October"),
		loc.Get("November"), loc.Get("December"),
	}[m-1]
}
