package projects

import (
	"context"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/memberscmd"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

// The flags of bp p calendar.
const (
	flagFrom = "from"
	flagTo   = "to"
	// calendarDays is the span of bp p calendar without --to.
	calendarDays = 30
)

func calendarCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "calendar",
		Aliases:   []string{"cal"},
		Usage:     loc.Get("Show a project's calendar: due dates of tasks and milestones, and sprints"),
		ArgsUsage: loc.Get("<project>"),
		Flags: []cli.Flag{
			&cli.StringFlag{Name: flagFrom, Usage: loc.Get("from this `day`: today (the default), 2026-12-01, -7d...")},
			&cli.StringFlag{
				Name:  flagTo,
				Usage: loc.Get("up to this `day`, excluded: 30 days after --from by default, 366 at most"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			now := time.Now()
			from := when.Day(now)
			var err error
			if cmd.IsSet(flagFrom) {
				if from, err = when.Parse(cmd.String(flagFrom), now, false); err != nil {
					return app.UsageError{Err: loc.Errorf("--from takes a day, such as today, 2026-12-01 or -7d")}
				}
			}
			to := from.AddDate(0, 0, calendarDays)
			if cmd.IsSet(flagTo) {
				if to, err = when.Parse(cmd.String(flagTo), now, false); err != nil {
					return app.UsageError{Err: loc.Errorf("--to takes a day, such as 2026-12-31 or +2w")}
				}
			}
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			res, err := r.Client().CalendarsProjectsProjectEventsGetWithResponse(ctx, p.Id,
				&api.CalendarsProjectsProjectEventsGetParams{XBusypeopleWorkspace: r.Workspace(), From: from, To: to})
			if err != nil {
				return st.APIError(ws, err)
			}
			w := st.Printer.List(loc.Get("WHEN"), loc.Get("KIND"), loc.Get("WHAT"), loc.Get("DONE")).
				Empty(loc.Get("Nothing in these days."))
			for _, item := range res.JSON200.List {
				if err = w.Add(
					item,
					itemWhen(loc, item),
					itemKind(st, item),
					itemTitle(st, item),
					yesNo(st, item.Done),
				); err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

func feedCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "feed",
		Usage: loc.Get("Manage the iCal feed of a project's calendar"),
		Description: loc.Get(
			"A calendar app subscribes to the feed's secret URL, given only when the feed is made: create makes a new one and ends the previous URL; revoke ends it.",
		),
		Commands: []*cli.Command{feedShowCommand(st), feedCreateCommand(st), feedRevokeCommand(st)},
	}
}

func feedShowCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbShow,
		Usage:     loc.Get("Say whether the project has a feed, and when an app last read it"),
		ArgsUsage: loc.Get("<project>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			res, err := r.Client().CalendarsProjectsProjectFeedGetWithResponse(
				ctx, p.Id, &api.CalendarsProjectsProjectFeedGetParams{XBusypeopleWorkspace: r.Workspace()})
			if err != nil {
				return st.APIError(ws, err)
			}
			f := res.JSON200
			return st.Printer.Object(f, []output.Field{
				{Label: loc.Get("Made"), Value: i18n.Moment(loc, f.CreatedAt.Local())},
				{Label: loc.Get("Last read"), Value: date(loc, f.LastUsedAt)},
			})
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

func feedCreateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      verbCreate,
		Usage:     loc.Get("Make a feed and print its secret URL, which ends the previous one"),
		ArgsUsage: loc.Get("<project>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			res, err := r.Client().CalendarsProjectsProjectFeedPostWithResponse(
				ctx, p.Id, &api.CalendarsProjectsProjectFeedPostParams{XBusypeopleWorkspace: r.Workspace()})
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Value(res.JSON201, deref(res.JSON201.Url))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

func feedRevokeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "revoke",
		Usage:     loc.Get("End the feed: apps subscribed to it stop getting the calendar"),
		ArgsUsage: loc.Get("<project>"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, r, p, err := openProject(ctx, st, cmd, 1)
			if err != nil {
				return err
			}
			if err = st.Confirm(ctx, loc.Get("End the calendar feed of %s?", p.Name)); err != nil {
				return err
			}
			err = memberscmd.NoContent(r.Client().CalendarsProjectsProjectFeedDeleteWithResponse(
				ctx, p.Id, &api.CalendarsProjectsProjectFeedDeleteParams{XBusypeopleWorkspace: r.Workspace()}))
			if err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Message(p, loc.Get("calendar feed of %s ended", p.Name))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteProjects(st)}})
}

// itemWhen is the day of a calendar item, or the days of a sprint.
func itemWhen(loc i18n.Locale, item api.CalendarsProjectItemOutput) string {
	start := i18n.Day(loc, item.Start.Local())
	if item.Kind != api.CalendarsProjectItemOutputKindSprint {
		return start
	}
	return start + " – " + i18n.Day(loc, item.End.Local().AddDate(0, 0, -1))
}

func itemKind(st *app.State, item api.CalendarsProjectItemOutput) string {
	switch item.Kind {
	case api.CalendarsProjectItemOutputKindMilestone:
		return st.Locale.Get("milestone")
	case api.CalendarsProjectItemOutputKindSprint:
		return st.Locale.Get("sprint")
	case api.CalendarsProjectItemOutputKindTask:
		return st.Locale.Get("task")
	default:
		return string(item.Kind)
	}
}

// itemTitle names a calendar item: #12 for a task, Sprint 3 for a sprint.
func itemTitle(st *app.State, item api.CalendarsProjectItemOutput) string {
	switch {
	case item.Kind == api.CalendarsProjectItemOutputKindSprint && item.Number != nil:
		return st.Locale.Get("Sprint %d", *item.Number)
	case item.Kind == api.CalendarsProjectItemOutputKindTask && item.Number != nil:
		return "#" + count(*item.Number) + " " + item.Title
	default:
		return item.Title
	}
}
