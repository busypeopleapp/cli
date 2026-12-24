// Package when reads the dates and times users give flags such as
// --since, --from and --to: a date, a date and time, a day name relative
// to today, or an offset from now. The words are read in English and in
// French, whatever the language of bp: a script works for everyone.
package when

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// ErrInvalid is a value Parse can't read.
var ErrInvalid = errors.New("not a date")

// Parse returns the time s names, relative to now, in now's location:
//   - 2026-12-01 (midnight), 2026-12-01T09:30 or 2026-12-01 09:30, RFC 3339;
//   - today, yesterday, tomorrow (midnight), now;
//   - a weekday (monday or mon...), at midnight: its last one when past is
//     true (--since monday), its next one otherwise, a week away for
//     today's;
//   - an offset from now: +2h, -3d, 1w (days and weeks, or Go durations
//     such as 90m), in 3d; unsigned, it goes back when past is true
//     (--since 7d), forward otherwise.
func Parse(s string, now time.Time, past bool) (time.Time, error) {
	s = strings.TrimSpace(s)
	word := words(s)
	switch word {
	case "now", "maintenant":
		return now, nil
	case "yesterday", "hier":
		return Day(now).AddDate(0, 0, -1), nil
	}
	if wd, ok := weekdayOf(word); ok && past {
		return Day(now).AddDate(0, 0, -daysBetween(wd, now.Weekday())), nil
	}
	if day, ok := dayOf(word, now); ok {
		return day, nil
	}
	for _, layout := range []string{time.DateOnly, "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, now.Location()); err == nil {
			return t, nil
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return offset(word, now, past)
}

// DueDay returns midnight of the day s names, for something due that day:
// what Parse reads, but an offset in hours, minutes or seconds. 2s would
// be today, for someone who means two weeks (semaines).
func DueDay(s string, now time.Time) (time.Time, error) {
	if _, err := time.ParseDuration(strings.TrimLeft(words(s), "+-")); err == nil {
		return time.Time{}, ErrInvalid
	}
	t, err := Parse(s, now, false)
	if err != nil {
		return time.Time{}, err
	}
	return Day(t), nil
}

// Moment returns the moment s names, for something due later such as a
// reminder, in now's location, and whether s gives a time of day (timed):
//   - in 2h, in 3d, +90m: an offset forward from now (timed);
//   - a day: 2026-12-24, today, tomorrow, or a weekday (monday... its next
//     one, a week on for today's), then maybe a time: tomorrow 9:00,
//     friday 17:30, 2026-12-24 08:00 (also 2026-12-24T08:00, demain 9h30);
//   - a time alone, 17:30: today's, or tomorrow's once past.
func Moment(s string, now time.Time) (time.Time, bool, error) {
	s = words(s)
	if strings.HasPrefix(s, "+") {
		t, err := offset(s, now, false)
		return t, err == nil, err
	}
	if clock, ok := clockOf(s); ok {
		t := at(Day(now), clock)
		if !t.After(now) {
			t = t.AddDate(0, 0, 1)
		}
		return t, true, nil
	}
	if len(s) > len(time.DateOnly) && s[len(time.DateOnly)] == 't' {
		s = s[:len(time.DateOnly)] + " " + s[len(time.DateOnly)+1:] // 2026-12-24T08:00
	}
	dayWord, clockWord, hasClock := strings.Cut(s, " ")
	day, ok := dayOf(dayWord, now)
	if !ok {
		return time.Time{}, false, ErrInvalid
	}
	if !hasClock {
		return day, false, nil
	}
	clock, ok := clockOf(clockWord)
	if !ok {
		return time.Time{}, false, ErrInvalid
	}
	return at(day, clock), true, nil
}

// On is Moment, for something that starts or ends around day: a time alone
// is that day's, even past.
func On(s string, day, now time.Time) (time.Time, bool, error) {
	if clock, ok := clockOf(strings.TrimSpace(s)); ok {
		return at(Day(day), clock), true, nil
	}
	return Moment(s, now)
}

// LocalZone returns the IANA name of the local time zone: TZ when it
// names one, else the zone /etc/localtime links to (macOS, most Linux);
// empty when neither says.
func LocalZone(getenv func(string) string, readlink func(string) (string, error)) string {
	if tz := strings.TrimPrefix(getenv("TZ"), ":"); tz != "" && tz != "Local" {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	target, err := readlink("/etc/localtime")
	if err != nil {
		return ""
	}
	if _, zone, ok := strings.Cut(target, "zoneinfo/"); ok {
		if _, err = time.LoadLocation(zone); err == nil {
			return zone
		}
	}
	return ""
}

// Day returns midnight of t's day.
func Day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// words is s in lower case, its spaces and apostrophes made simple, and
// "in 2h" (dans 2h) made the offset it is, +2h.
func words(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, "’", "'")), " "))
	for _, in := range []string{"in ", "dans "} {
		if rest, ok := strings.CutPrefix(s, in); ok {
			return "+" + strings.ReplaceAll(rest, " ", "")
		}
	}
	return s
}

// offset reads +2h, -3d (3j), 1w or a Go duration.
func offset(s string, now time.Time, past bool) (time.Time, error) {
	sign := 1
	switch {
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	case strings.HasPrefix(s, "-"):
		sign, s = -1, s[1:]
	case past:
		sign = -1
	}
	if s == "" {
		return time.Time{}, ErrInvalid
	}
	if unit := s[len(s)-1]; unit == 'd' || unit == 'j' || unit == 'w' {
		n, err := strconv.Atoi(s[:len(s)-1])
		if err != nil || n < 0 {
			return time.Time{}, ErrInvalid
		}
		if unit == 'w' {
			n *= 7
		}
		return now.AddDate(0, 0, sign*n), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return time.Time{}, ErrInvalid
	}
	return now.Add(time.Duration(sign) * d), nil
}

// clockOf reads a time of day, 9:00, 17:30, 9h or 17h30, as minutes after
// midnight.
func clockOf(s string) (int, bool) {
	h, m, ok := strings.Cut(s, ":")
	if !ok {
		if h, m, ok = strings.Cut(s, "h"); m == "" {
			m = "00"
		}
	}
	if !ok || len(m) != 2 || h == "" || len(h) > 2 {
		return 0, false
	}
	hours, errH := strconv.Atoi(h)
	minutes, errM := strconv.Atoi(m)
	if errH != nil || errM != nil || hours < 0 || hours > 23 || minutes < 0 || minutes > 59 {
		return 0, false
	}
	return hours*60 + minutes, true
}

// at is day at a time of day, in minutes after midnight.
func at(day time.Time, clock int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), clock/60, clock%60, 0, 0, day.Location())
}

// dayOf reads a day: a date, today, tomorrow, or a weekday's next one.
func dayOf(s string, now time.Time) (time.Time, bool) {
	today := Day(now)
	switch s {
	case "today", "aujourd'hui":
		return today, true
	case "tomorrow", "demain":
		return today.AddDate(0, 0, 1), true
	}
	if t, err := time.ParseInLocation(time.DateOnly, s, now.Location()); err == nil {
		return t, true
	}
	if wd, ok := weekdayOf(s); ok {
		return today.AddDate(0, 0, daysBetween(now.Weekday(), wd)), true
	}
	return time.Time{}, false
}

// weekdayOf reads a weekday, or its first three letters.
func weekdayOf(s string) (time.Weekday, bool) {
	for wd, french := range []string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"} {
		for _, name := range []string{strings.ToLower(time.Weekday(wd).String()), french} {
			if s == name || s == name[:3] {
				return time.Weekday(wd), true
			}
		}
	}
	return 0, false
}

// daysBetween is how many days after from the next to is, 1 to 7.
func daysBetween(from, to time.Weekday) int {
	return (int(to)-int(from)+6)%7 + 1
}
