package workspace

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
)

const (
	flagDay       = "day"
	flagTimezone  = "timezone"
	flagAddExempt = "add-exempt"
	flagRmExempt  = "rm-exempt"

	clock    = "15:04"
	midnight = "24:00" // The end of a day.
)

// days are the week days, as the API names them.
var days = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

// shortDay is how many letters name a day.
const shortDay = 3

func hoursCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:     "work-hours",
		Aliases:  []string{"hours"},
		Usage:    loc.Get("Read and set the working days and hours"),
		Commands: []*cli.Command{hoursGetCommand(st), hoursSetCommand(st)},
	}
}

func hoursGetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  verbGet,
		Usage: loc.Get("Show the working hours, and what is refused outside of them"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			h, err := o.hours(ctx)
			if err != nil {
				return err
			}
			list := make([]output.Field, 0, len(days))
			for _, day := range days {
				list = append(list, output.Field{Label: dayName(st, day), Value: ranges(st, h.Schedule[day])})
			}
			// Without their names, their ids.
			names, _ := o.r.MemberNames(ctx, nil, h.Exempt...)
			exempt := make([]string, len(h.Exempt))
			for i, id := range h.Exempt {
				exempt[i] = cmp.Or(names[id], id.String())
			}
			var refused []string
			for _, r := range []struct {
				on   bool
				name string
			}{
				{h.Restrictions.Calendar, loc.Get("calendar events")},
				{h.Restrictions.Calls, loc.Get("calls")},
				{h.Restrictions.Chat, loc.Get("chat messages")},
			} {
				if r.on {
					refused = append(refused, r.name)
				}
			}
			list = append(list,
				output.Field{Label: loc.Get("Time zone"), Value: h.TimeZone},
				output.Field{
					Label: loc.Get("Refused outside"), Value: cmp.Or(strings.Join(refused, ", "), loc.Get("nothing")),
				},
				output.Field{Label: loc.Get("Exempt"), Value: cmp.Or(strings.Join(exempt, ", "), loc.Get("nobody"))},
			)
			return st.Printer.Object(h, list)
		},
	}
}

func hoursSetCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:  verbSet,
		Usage: loc.Get("Change the working hours, the time zone and who is exempt"),
		Description: loc.Get(
			"For the admins of the workspace. Only what is given changes: --day mon-fri=09:00-12:00,14:00-18:00 --day sat=off. What is refused outside of these hours is in the settings workhours.restrict_*.",
		),
		// Commas separate the ranges of a day.
		DisableSliceFlagSeparator: true,
		Flags: []cli.Flag{
			&cli.StringSliceFlag{
				Name: flagDay,
				Usage: loc.Get(
					"the hours of a `day`, or of several: mon=09:00-18:00, mon-fri=..., sat=off; repeatable",
				),
			},
			&cli.StringFlag{
				Name:    flagTimezone,
				Aliases: []string{"tz"},
				Usage:   loc.Get("the time `zone` of the workspace, such as Europe/Paris"),
			},
			&cli.StringSliceFlag{
				Name: flagAddExempt, Usage: loc.Get("a `member` nothing is refused to; repeatable"),
			},
			&cli.StringSliceFlag{Name: flagRmExempt, Usage: loc.Get("a `member` no longer exempt; repeatable")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return setHours(ctx, st, cmd) },
	}, complete.Spec{Flags: map[string]complete.Func{
		flagAddExempt: refs.CompleteMembers(st),
		flagRmExempt:  refs.CompleteMembers(st),
		flagTimezone: func(context.Context, *cli.Command) ([]complete.Value, error) {
			if st.Zone == "" {
				return nil, nil
			}
			return []complete.Value{{Value: st.Zone, Description: loc.Get("the one of this computer")}}, nil
		},
	}})
}

func setHours(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if err := noArgs(st, cmd); err != nil {
		return err
	}
	if !slices.ContainsFunc([]string{flagDay, flagTimezone, flagAddExempt, flagRmExempt}, cmd.IsSet) {
		return app.UsageError{
			Err: loc.Errorf("nothing to change: give --day, --timezone, --add-exempt or --rm-exempt"),
		}
	}
	changes, err := schedule(st, cmd.StringSlice(flagDay))
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	h, err := o.hours(ctx)
	if err != nil {
		return err
	}
	exempt, err := o.exempt(ctx, cmd, h.Exempt)
	if err != nil {
		return err
	}
	if zone := cmd.String(flagTimezone); zone != "" {
		if _, err = o.setSettings(ctx, map[string]*string{settingTimeZone: &zone}, false); err != nil {
			return err
		}
	}
	in := api.WorkspacesPutWorkHoursInput{Exempt: exempt, Schedule: map[string][]api.WorkspacesWorkRange{}}
	for _, day := range days {
		in.Schedule[day] = h.Schedule[day]
		if to, given := changes[day]; given {
			in.Schedule[day] = to
		}
	}
	res, err := o.c.WorkspacesWorkHoursPutWithResponse(ctx,
		&api.WorkspacesWorkHoursPutParams{XBusypeopleWorkspace: o.r.Workspace()}, in)
	if err != nil {
		return o.r.APIError(err)
	}
	return st.Printer.Message(res.JSON200, loc.Get("working hours changed"))
}

func (o *opened) hours(ctx context.Context) (*api.WorkspacesWorkHoursOutput, error) {
	res, err := o.c.WorkspacesWorkHoursGetWithResponse(ctx,
		&api.WorkspacesWorkHoursGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.r.APIError(err)
	}
	return res.JSON200, nil
}

// exempt are the members exempt, changed as the flags say.
func (o *opened) exempt(ctx context.Context, cmd *cli.Command, now []uuid.UUID) ([]uuid.UUID, error) {
	list := append([]uuid.UUID{}, now...)
	for _, ref := range cmd.StringSlice(flagAddExempt) {
		m, err := o.r.Member(ctx, ref)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(list, m.ID) {
			list = append(list, m.ID)
		}
	}
	for _, ref := range cmd.StringSlice(flagRmExempt) {
		m, err := o.r.Member(ctx, ref)
		if err != nil {
			return nil, err
		}
		list = slices.DeleteFunc(list, func(id uuid.UUID) bool { return id == m.ID })
	}
	return list, nil
}

// schedule reads the --day flags: the ranges of each day given, none for
// a day off.
func schedule(st *app.State, flags []string) (map[string][]api.WorkspacesWorkRange, error) {
	out := map[string][]api.WorkspacesWorkRange{}
	for _, text := range flags {
		names, hours, _ := strings.Cut(text, "=")
		which := daysOf(names)
		list, ok := rangesOf(hours)
		if which == nil || !ok {
			return nil, app.UsageError{Err: st.Locale.Errorf(
				"--day %s is not a day and its hours, such as mon-fri=09:00-12:00,14:00-18:00 or sat=off", text,
			)}
		}
		for _, day := range which {
			out[day] = list
		}
	}
	return out, nil
}

// daysOf are the days of mon, monday or mon-fri; nil for none.
func daysOf(text string) []string {
	index := func(name string) int {
		name = strings.ToLower(strings.TrimSpace(name))
		return slices.IndexFunc(days, func(d string) bool { return d == name || d[:shortDay] == name })
	}
	from, to, several := strings.Cut(text, "-")
	first := index(from)
	if first < 0 {
		return nil
	}
	if !several {
		return days[first : first+1]
	}
	last := index(to)
	if last < first {
		return nil
	}
	return days[first : last+1]
}

// rangesOf reads 09:00-12:00,14:00-18:00, or off: in order, without one
// over another.
func rangesOf(text string) ([]api.WorkspacesWorkRange, bool) {
	list := []api.WorkspacesWorkRange{}
	if text == off {
		return list, true
	}
	before := ""
	for part := range strings.SplitSeq(text, ",") {
		from, to, _ := strings.Cut(part, "-")
		start, okStart := hour(from)
		end, okEnd := hour(to)
		// As text, since every hour has the same length.
		if !okStart || !okEnd || start == midnight || end <= start || start < before {
			return nil, false
		}
		before = end
		list = append(list, api.WorkspacesWorkRange{Start: start, End: end})
	}
	return list, true
}

// hour reads 9:00 or 09:00 as 09:00.
func hour(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == midnight {
		return text, true
	}
	t, err := time.Parse(clock, text)
	return t.Format(clock), err == nil
}

func ranges(st *app.State, list []api.WorkspacesWorkRange) string {
	if len(list) == 0 {
		return st.Locale.Get("not worked")
	}
	parts := make([]string, len(list))
	for i, r := range list {
		parts[i] = i18n.ISOClock(st.Locale, r.Start) + "-" + i18n.ISOClock(st.Locale, r.End)
	}
	return strings.Join(parts, ", ")
}

func dayName(st *app.State, day string) string {
	loc := st.Locale
	switch day {
	case "monday":
		return loc.Get("Monday")
	case "tuesday":
		return loc.Get("Tuesday")
	case "wednesday":
		return loc.Get("Wednesday")
	case "thursday":
		return loc.Get("Thursday")
	case "friday":
		return loc.Get("Friday")
	case "saturday":
		return loc.Get("Saturday")
	case "sunday":
		return loc.Get("Sunday")
	default:
		return day
	}
}
