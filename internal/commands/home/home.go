// Package home is bp home (h): what needs the user, their work at a
// glance, who they work with and the pages they read first.
package home

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command is bp home.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "home",
		Aliases: []string{"h"},
		Usage:   loc.Get("What needs me, my tasks and my next events"),
		Description: loc.Get(
			"Without a subcommand, the dashboard: what needs you (as bp home summary counts it), your first open tasks, overdue first, and your events of the next 7 days.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runDashboard(ctx, st, cmd) },
		Commands: []*cli.Command{
			summaryCommand(st),
			pulseCommand(st),
			teamCommand(st),
			readFirstCommand(st),
		},
	}
}

// How much the dashboard shows.
const (
	dashboardTasks  = 10
	dashboardEvents = 10
	eventsAhead     = 7 * 24 * time.Hour
)

// dashboard is bp home in JSON.
type dashboard struct {
	Summary api.HomeSummaryOutput           `json:"summary"`
	Tasks   []api.ProjectsMyTaskOutput      `json:"tasks"`
	Events  []api.CalendarsOccurrenceOutput `json:"events"`
}

// opened is a session with its resolver.
type opened struct {
	ws *session.Workspace
	r  *refs.Resolver
	c  *api.ClientWithResponses
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{ws: ws, r: refs.New(st, ws, c), c: c}, nil
}

func noArgs(st *app.State, cmd *cli.Command) error {
	if cmd.Args().Len() != 0 {
		return app.UsageError{Err: st.Locale.Errorf("%s takes no argument", cmd.FullName())}
	}
	return nil
}

func runDashboard(ctx context.Context, st *app.State, cmd *cli.Command) error {
	if err := noArgs(st, cmd); err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	var d dashboard
	if d.Summary, err = o.summary(ctx, st); err != nil {
		return err
	}
	rng := paging.Range(0, dashboardTasks)
	tasks, err := o.c.ProjectsTasksMineGetWithResponse(ctx,
		&api.ProjectsTasksMineGetParams{XBusypeopleWorkspace: o.r.Workspace(), Range: &rng})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	mine, err := paging.Raw(tasks.JSON200, tasks.Body) // 206 is not in the spec.
	if err != nil {
		return err //nolint:wrapcheck // Says that the list is unreadable.
	}
	d.Tasks = mine.List
	if d.Events, err = o.nextEvents(ctx, st); err != nil {
		return err
	}
	return st.Printer.Markdown(ctx, d, dashboardText(st.Locale, d))
}

// summary counts what needs the user.
func (o *opened) summary(ctx context.Context, st *app.State) (api.HomeSummaryOutput, error) {
	res, err := o.c.HomeSummaryGetWithResponse(ctx, &api.HomeSummaryGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return api.HomeSummaryOutput{}, st.APIError(o.ws, err)
	}
	return *res.JSON200, nil
}

// nextEvents lists the user's events of the next days, from their default
// calendar; none when the workspace has no calendars.
func (o *opened) nextEvents(ctx context.Context, st *app.State) ([]api.CalendarsOccurrenceOutput, error) {
	ws := o.r.Workspace()
	cals, err := o.c.CalendarsGetWithResponse(ctx, &api.CalendarsGetParams{XBusypeopleWorkspace: ws})
	if isForbidden(err) {
		return nil, nil
	}
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	for _, cal := range cals.JSON200.List {
		if !cal.Default {
			continue
		}
		now := time.Now()
		res, errEvents := o.c.CalendarsIdEventsGetWithResponse(ctx, cal.Id, &api.CalendarsIdEventsGetParams{
			XBusypeopleWorkspace: ws, From: now, To: now.Add(eventsAhead),
		})
		if errEvents != nil {
			return nil, st.APIError(o.ws, errEvents)
		}
		var events []api.CalendarsOccurrenceOutput
		for _, e := range res.JSON200.List {
			if e.Status != api.CalendarsOccurrenceOutputStatusCancelled && len(events) < dashboardEvents {
				events = append(events, e)
			}
		}
		return events, nil
	}
	return nil, nil
}

// isForbidden tells an API error of status 403: calendars turned off.
func isForbidden(err error) bool {
	var apiErr *api.APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden
}

// dashboardText is the dashboard in Markdown.
func dashboardText(loc i18n.Locale, d dashboard) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n\n", loc.Get("Needs me"))
	needs := needsLines(loc, d.Summary)
	if len(needs) == 0 {
		fmt.Fprintf(&b, "%s\n", loc.Get("Nothing needs you."))
	}
	for _, line := range needs {
		fmt.Fprintf(&b, "- %s\n", line)
	}
	fmt.Fprintf(&b, "\n## %s\n\n", loc.Get("My tasks"))
	if len(d.Tasks) == 0 {
		fmt.Fprintf(&b, "%s\n", loc.Get("No open task."))
	}
	for _, t := range d.Tasks {
		fmt.Fprintf(&b, "- #%d %s · %s", t.Number, t.Name, t.Project.Slug)
		if t.DueDate != nil {
			fmt.Fprintf(&b, " · %s", loc.Get("due %s", t.DueDate.Local().Format(time.DateOnly)))
		}
		b.WriteString("\n")
	}
	if len(d.Tasks) == dashboardTasks {
		fmt.Fprintf(&b, "\n%s\n", loc.Get("All of them: `bp t mine`."))
	}
	fmt.Fprintf(&b, "\n## %s\n\n", loc.Get("Next events"))
	if len(d.Events) == 0 {
		fmt.Fprintf(&b, "%s\n", loc.Get("No event in the next 7 days."))
	}
	for _, e := range d.Events {
		fmt.Fprintf(&b, "- %s %s\n", agenda.When(loc, e), agenda.Title(loc, e))
	}
	return b.String()
}

// needsLines are the counts of what needs the user, those not zero.
func needsLines(loc i18n.Locale, s api.HomeSummaryOutput) []string {
	var lines []string
	add := func(n int64, line string) {
		if n > 0 {
			lines = append(lines, line)
		}
	}
	add(s.TasksOverdue, loc.GetN("%d overdue task", "%d overdue tasks", int(s.TasksOverdue), s.TasksOverdue))
	add(s.TasksDueToday, loc.GetN("%d task due today", "%d tasks due today", int(s.TasksDueToday), s.TasksDueToday))
	add(s.Invitations, loc.GetN("%d invitation to answer", "%d invitations to answer", int(s.Invitations),
		s.Invitations))
	add(s.ReviewsDue, loc.GetN("%d page to review", "%d pages to review", int(s.ReviewsDue), s.ReviewsDue))
	add(s.Mentions, loc.GetN("%d unread mention", "%d unread mentions", int(s.Mentions), s.Mentions))
	add(s.RemindersDue, loc.GetN("%d overdue reminder", "%d overdue reminders", int(s.RemindersDue),
		s.RemindersDue))
	add(s.NotificationsUnread, loc.GetN("%d unread notification", "%d unread notifications",
		int(s.NotificationsUnread), s.NotificationsUnread))
	return lines
}
