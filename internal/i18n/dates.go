package i18n

import (
	"strconv"
	"strings"
	"time"
)

// The layouts of the dates scripts read, whatever the locale.
const (
	isoMoment = "2006-01-02 15:04"
	isoClock  = "15:04"
	isoMonth  = "2006-01"
)

// Every function here writes a time as it is given: call Local first for one
// that is not a day. They write ISO dates unless loc.LocalDates.

// Day is the day of t, short: Dec 31, 2026, or 31/12/2026.
func Day(loc Locale, t time.Time) string {
	if !loc.LocalDates() {
		return t.Format(time.DateOnly)
	}
	return t.Format(dayLayout(loc))
}

// Clock is the time of day of t: 5:30 PM, or 17:30.
func Clock(loc Locale, t time.Time) string {
	if !loc.LocalDates() {
		return t.Format(isoClock)
	}
	return t.Format(clockLayout(loc))
}

// ExactClock is Clock, with the seconds.
func ExactClock(loc Locale, t time.Time) string {
	if !loc.LocalDates() {
		return t.Format(time.TimeOnly)
	}
	return t.Format(loc.GetC("time with seconds, a Go layout", "3:04:05 PM"))
}

// Moment is Day, then Clock.
func Moment(loc Locale, t time.Time) string {
	return Day(loc, t) + " " + Clock(loc, t)
}

// ExactMoment is Day, then ExactClock.
func ExactMoment(loc Locale, t time.Time) string {
	return Day(loc, t) + " " + ExactClock(loc, t)
}

// ISODay is Day of a day the API writes, such as 2026-12-31; another text
// stays as it is.
func ISODay(loc Locale, day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return Day(loc, t)
}

// ISOClock is Clock of a time the API writes, such as 17:30; another text
// stays as it is.
func ISOClock(loc Locale, clock string) string {
	t, err := time.Parse(isoClock, clock)
	if err != nil {
		return clock
	}
	return Clock(loc, t)
}

// Date is the day of t in words, for the details of one thing: Thursday,
// December 31, 2026, or jeudi 31 décembre 2026.
func Date(loc Locale, t time.Time) string {
	if !loc.LocalDates() {
		return t.Format(time.DateOnly)
	}
	day := strconv.Itoa(t.Day())
	if t.Day() == 1 {
		day = loc.GetC("first day of a month, in a date", "1")
	}
	// The weekday, the month, the day, the year.
	return loc.GetC(
		"date",
		"%[1]s, %[2]s %[3]s, %[4]d",
		weekday(loc, t.Weekday()),
		Month(loc, t.Month()),
		day,
		t.Year(),
	)
}

// DateTime is Date, with the time of t.
func DateTime(loc Locale, t time.Time) string {
	if !loc.LocalDates() {
		return t.Format(isoMoment)
	}
	return loc.GetC("date and time", "%s at %s", Date(loc, t), Clock(loc, t))
}

// MonthYear is the month of t: December 2026.
func MonthYear(loc Locale, t time.Time) string {
	if !loc.LocalDates() {
		return t.Format(isoMonth)
	}
	return Month(loc, t.Month()) + " " + strconv.Itoa(t.Year())
}

// Month is the name of m, as it is written in a date.
func Month(loc Locale, m time.Month) string {
	return [...]string{
		loc.Get("January"), loc.Get("February"), loc.Get("March"), loc.Get("April"), loc.GetC("month", "May"),
		loc.Get("June"), loc.Get("July"), loc.Get("August"), loc.Get("September"), loc.Get("October"),
		loc.Get("November"), loc.Get("December"),
	}[m-1]
}

// ParseMoment reads the date a text written with Day or Moment starts with,
// and its time if any: tables sort by it, since the text itself doesn't sort.
func ParseMoment(loc Locale, text string) (time.Time, bool) {
	day, clock := time.DateOnly, isoClock
	if loc.LocalDates() {
		day, clock = dayLayout(loc), clockLayout(loc)
	}
	words := strings.Fields(strings.ReplaceAll(text, "–", " – "))
	for _, layout := range []string{day + " " + clock, day} {
		n := len(strings.Fields(layout))
		if len(words) < n {
			continue
		}
		start := strings.TrimSuffix(strings.Join(words[:n], " "), ",")
		if t, err := time.Parse(layout, start); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func dayLayout(loc Locale) string {
	return loc.GetC("short date, a Go layout", "Jan 2, 2006")
}

func clockLayout(loc Locale) string {
	return loc.GetC("time, a Go layout", "3:04 PM")
}

func weekday(loc Locale, day time.Weekday) string {
	return [...]string{
		loc.GetC("in a date", "Sunday"), loc.GetC("in a date", "Monday"), loc.GetC("in a date", "Tuesday"),
		loc.GetC("in a date", "Wednesday"), loc.GetC("in a date", "Thursday"), loc.GetC("in a date", "Friday"),
		loc.GetC("in a date", "Saturday"),
	}[day]
}
