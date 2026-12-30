package calendar

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"time"

	"busypeople.tech/server/pkg/api"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

const (
	flagYear     = "year"
	flagDuration = "duration"
	flagAfter    = "after"
)

func statsCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "stats",
		Usage: loc.Get("Count the time my events take, by day or by month"),
		Description: loc.Get(
			"This week's, by day; --month and --year count a whole month or year. Counts the events of my own calendars and the invitations I accepted or answered maybe; the time is that of busy events with hours, once when they overlap.",
		),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagWeek, Usage: loc.Get("counts a week, from Monday (the default)")},
			&cli.BoolFlag{Name: flagMonth, Usage: loc.Get("counts a month")},
			&cli.BoolFlag{Name: flagYear, Usage: loc.Get("counts a year")},
			dateFlag(st),
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() > 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			day, err := dayOf(st, cmd)
			if err != nil {
				return err
			}
			p, err := periodOf(st, cmd, day)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.r.Client().CalendarsStatsGetWithResponse(ctx, &api.CalendarsStatsGetParams{
				XBusypeopleWorkspace: o.r.Workspace(), Period: p.kind,
				Start: openapi_types.Date{Time: p.start}, TimeZone: zone(st),
			})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			s := res.JSON200
			fields := []output.Field{
				{Label: loc.Get("From"), Value: i18n.Day(loc, p.start)},
				{Label: loc.Get("Events"), Value: strconv.FormatInt(s.Events, 10)},
				{Label: loc.Get("Time"), Value: hours(s.Hours)},
			}
			for i, h := range s.Buckets {
				fields = append(fields, output.Field{Label: p.bucket(loc, i), Value: hours(h)})
			}
			return st.Printer.Object(s, fields)
		},
	}
}

// period is what stats counts, from its first day.
type period struct {
	kind  api.CalendarsStatsGetParamsPeriod
	start time.Time
}

// periodOf is the period the flags name, around day.
func periodOf(st *app.State, cmd *cli.Command, day time.Time) (period, error) {
	given := 0
	for _, name := range []string{flagWeek, flagMonth, flagYear} {
		if cmd.Bool(name) {
			given++
		}
	}
	switch {
	case given > 1:
		return period{}, app.UsageError{Err: st.Locale.Errorf("give one of --week, --month and --year")}
	case cmd.Bool(flagYear):
		return period{kind: api.Year, start: day.AddDate(0, 0, 1-day.YearDay())}, nil
	case cmd.Bool(flagMonth):
		start, _ := agenda.Month.Range(day)
		return period{kind: api.Month, start: start}, nil
	default:
		start, _ := agenda.Week.Range(day)
		return period{kind: api.Week, start: start}, nil
	}
}

// bucket names the i-th day or month counted.
func (p period) bucket(loc i18n.Locale, i int) string {
	if p.kind == api.Year {
		return i18n.MonthYear(loc, p.start.AddDate(0, i, 0))
	}
	return i18n.Day(loc, p.start.AddDate(0, 0, i))
}

func freeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "free",
		Usage:     loc.Get("Find the next time a member and I are both free"),
		ArgsUsage: loc.Get("<member>"),
		Description: loc.Get(
			"Within the working hours of the workspace and the next 30 days; me finds when I am free. Exit code 4 when there is none.",
		),
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  flagDuration,
				Usage: loc.Get("for this `long`: 30m, 1h30m, up to 24h; the workspace's setting by default"),
			},
			&cli.StringFlag{
				Name: flagAfter,
				Usage: loc.Get(
					"from this `moment` on: now (the default), in 2h, tomorrow, friday 14:00, 2026-12-24 08:00",
				),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			args, err := st.Args(ctx, cmd,
				app.Field{Title: loc.Get("Member"), Required: true, Complete: refs.CompleteMembers(st)})
			if err != nil {
				return err
			}
			if len(args) != 1 {
				return usage(st, cmd)
			}
			params, err := freeParams(st, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			m, err := o.r.Member(ctx, args[0])
			if err != nil {
				return err
			}
			params.XBusypeopleWorkspace = o.r.Workspace()
			res, err := o.r.Client().CalendarsMembersUserNextFreeGetWithResponse(ctx, m.ID, params)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			slot := res.JSON200
			if slot.Start == nil || slot.End == nil {
				return exitcode.New(exitcode.NotFound, loc.Errorf("no free time of %d minutes before %s",
					slot.Duration, i18n.Day(loc, slot.SearchedUntil.Local())))
			}
			return st.Printer.Value(slot, fmt.Sprintf("%s – %s",
				i18n.Moment(loc, slot.Start.Local()), i18n.Clock(loc, slot.End.Local())))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteMembers(st)}})
}

// freeParams is what the flags of free ask for.
func freeParams(st *app.State, cmd *cli.Command) (*api.CalendarsMembersUserNextFreeGetParams, error) {
	params := &api.CalendarsMembersUserNextFreeGetParams{}
	if cmd.IsSet(flagDuration) {
		var err error
		if params.Duration, err = minutes(st, cmd.String(flagDuration)); err != nil {
			return nil, err
		}
	}
	if cmd.IsSet(flagAfter) {
		after, _, err := when.Moment(cmd.String(flagAfter), time.Now())
		if err != nil {
			return nil, app.UsageError{
				Err: st.Locale.Errorf("--after takes a moment, such as tomorrow, or friday 14:00"),
			}
		}
		params.From = &after
	}
	return params, nil
}

// minutes reads a length of time the server takes: 5 minutes to a day, by
// 5 minutes.
func minutes(st *app.State, text string) (*int32, error) {
	const step, most = 5 * time.Minute, 24 * time.Hour
	d, err := time.ParseDuration(text)
	if err != nil || d < step || d > most || d%step != 0 {
		return nil, app.UsageError{
			Err: st.Locale.Errorf("--duration takes 5m to 24h, by 5 minutes, such as 30m or 1h30m"),
		}
	}
	return new(int32(d / time.Minute)), nil
}

// zone is the local time zone, UTC when the computer doesn't tell.
func zone(st *app.State) string {
	return cmp.Or(st.Zone, "UTC")
}

func hours(h float64) string {
	return strconv.FormatFloat(h, 'f', -1, 64) + " h"
}
