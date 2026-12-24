package agenda

import (
	"context"
	"slices"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

// completedDays is how far ahead CompleteEvents looks.
const completedDays = 30

// weekly is the frequency of a rule repeating by the week.
const weekly = "WEEKLY"

// weekdayCodes are the days of a repeat rule, from Monday.
var weekdayCodes = []string{"MO", "TU", "WE", "TH", "FR", "SA", "SU"}

// WeekdayCode is the code of a day of the week in a repeat rule.
func WeekdayCode(day time.Weekday) string {
	return weekdayCodes[(int(day)+weekDays-1)%weekDays]
}

// Repeats says a repeat rule (RFC 5545) in words when it is a simple one;
// the rule itself otherwise.
func Repeats(loc i18n.Locale, rule string) string {
	parts := map[string]string{}
	for part := range strings.SplitSeq(rule, ";") {
		name, val, _ := strings.Cut(part, "=")
		parts[name] = val
	}
	freq, days, monthDay := parts["FREQ"], parts["BYDAY"], parts["BYMONTHDAY"]
	delete(parts, "FREQ")
	delete(parts, "BYDAY")
	delete(parts, "BYMONTHDAY")
	if len(parts) > 0 {
		return oneLine(rule)
	}
	switch {
	case freq == "DAILY" && days == "" && monthDay == "":
		return loc.Get("every day")
	case freq == weekly && days == "" && monthDay == "":
		return loc.Get("every week")
	case freq == weekly && days == strings.Join(weekdayCodes[:5], ",") && monthDay == "":
		return loc.Get("every weekday")
	case freq == weekly && monthDay == "":
		if names, ok := dayNames(loc, days); ok {
			return loc.Get("every week: %s", names)
		}
	case freq == "MONTHLY" && days == "" && monthDay == "":
		return loc.Get("every month")
	case freq == "MONTHLY" && days == "" && !strings.ContainsAny(monthDay, ",-"):
		return loc.Get("every month, on day %s", oneLine(monthDay))
	case freq == "YEARLY" && days == "" && monthDay == "":
		return loc.Get("every year")
	}
	return oneLine(rule)
}

// Invited are the people invited, one a line, with their answers; names
// are those of the members.
func Invited(
	loc i18n.Locale,
	names map[uuid.UUID]string,
	members *[]api.CalendarsAttendeeOutput,
	others *[]api.CalendarsExternalAttendeeOutput,
) []string {
	var list []string
	add := func(name, answer string, comment *string) {
		text := name + " · " + Answer(loc, answer)
		if comment != nil && *comment != "" {
			text += " · " + oneLine(*comment)
		}
		list = append(list, text)
	}
	if members != nil {
		for _, a := range *members {
			add(Person(names, a.User), string(a.Answer), a.Comment)
		}
	}
	if others != nil {
		for _, a := range *others {
			add(a.Email, string(a.Answer), a.Comment)
		}
	}
	return list
}

// Person names a member, by the start of their id when names lacks them.
func Person(names map[uuid.UUID]string, id uuid.UUID) string {
	if name := names[id]; name != "" {
		return oneLine(name)
	}
	return id.String()[:8]
}

// Clean keeps the lines of a text, without what drives a terminal.
func Clean(text string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && (r < ' ' || r == 0x7f) {
			return ' '
		}
		return r
	}, ansi.Strip(text))
}

// CompleteEvents completes the events of the next 30 days in the calendars
// the user shows, by id, with their title and their next time.
func CompleteEvents(st *app.State) complete.Func {
	return refs.Cached(st, func(*cli.Command) string { return "events" },
		func(ctx context.Context, r *refs.Resolver, _ *cli.Command) ([]complete.Value, error) {
			today := when.Day(time.Now())
			events, err := Client{St: st, R: r}.Events(ctx, today, today.AddDate(0, 0, completedDays))
			if err != nil {
				return nil, err
			}
			var values []complete.Value
			for _, e := range events {
				id := e.Event.String()
				if e.Details == nil ||
					slices.ContainsFunc(values, func(v complete.Value) bool { return v.Value == id }) {
					continue // Nothing to show of it, or a later occurrence.
				}
				occ := e.CalendarsOccurrenceOutput
				values = append(values, complete.Value{
					Value: id, Description: Title(st.Locale, occ) + ", " + When(st.Locale, occ),
				})
			}
			return values, nil
		})
}

// dayNames names the days of a weekly rule.
func dayNames(loc i18n.Locale, codes string) (string, bool) {
	var names []string
	for code := range strings.SplitSeq(codes, ",") {
		i := slices.Index(weekdayCodes, code)
		if i < 0 {
			return "", false
		}
		names = append(names, weekday(loc, time.Date(2024, time.January, 1+i, 0, 0, 0, 0, time.UTC))) // A Monday.
	}
	return strings.Join(names, ", "), true
}
