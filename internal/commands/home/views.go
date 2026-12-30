package home

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

func summaryCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "summary",
		Usage: loc.Get("Count what needs me"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			s, err := o.summary(ctx, st)
			if err != nil {
				return err
			}
			count := func(n int64) string { return strconv.FormatInt(n, 10) }
			return st.Printer.Object(s, []output.Field{
				{Label: loc.Get("Overdue tasks"), Value: count(s.TasksOverdue)},
				{Label: loc.Get("Tasks due today"), Value: count(s.TasksDueToday)},
				{Label: loc.Get("Invitations"), Value: count(s.Invitations)},
				{Label: loc.Get("Pages to review"), Value: count(s.ReviewsDue)},
				{Label: loc.Get("Unread mentions"), Value: count(s.Mentions)},
				{Label: loc.Get("Overdue reminders"), Value: count(s.RemindersDue)},
				{Label: loc.Get("Unread notifications"), Value: count(s.NotificationsUnread)},
			})
		},
	}
}

func pulseCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "pulse",
		Usage: loc.Get("My week in figures, and my most active projects"),
		Description: loc.Get(
			"Open tasks and tasks done this week in your projects, pages in review, your events this week, and your 10 most recently active projects with their current sprint. The week starts on Monday.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.HomePulseGetWithResponse(
				ctx,
				&api.HomePulseGetParams{XBusypeopleWorkspace: o.r.Workspace()},
			)
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Markdown(ctx, res.JSON200, pulseText(loc, *res.JSON200))
		},
	}
}

// pulseText is the pulse in Markdown.
func pulseText(loc i18n.Locale, p api.HomePulseOutput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n\n", loc.Get("This week"))
	fmt.Fprintf(&b, "- **%s:** %d\n", loc.Get("Open tasks"), p.OpenTasks)
	fmt.Fprintf(&b, "- **%s:** %d\n", loc.Get("Done this week"), p.DoneThisWeek)
	fmt.Fprintf(&b, "- **%s:** %d\n", loc.Get("Pages in review"), p.ReviewsWaiting)
	fmt.Fprintf(&b, "- **%s:** %d\n", loc.Get("Events this week"), p.EventsThisWeek)
	if len(p.Projects) == 0 {
		return b.String()
	}
	fmt.Fprintf(&b, "\n## %s\n\n", loc.Get("Projects"))
	for _, pr := range p.Projects {
		fmt.Fprintf(&b, "- **%s** %s · %s", pr.Slug, pr.Name,
			loc.GetN("%d open task", "%d open tasks", int(pr.OpenedTasksCount), pr.OpenedTasksCount))
		if s := pr.Sprint; s != nil {
			fmt.Fprintf(&b, " · %s", loc.Get("sprint %d: %d/%d done, %s to %s",
				s.Number, s.DoneTasksCount, s.TasksCount, i18n.ISODay(loc, s.StartDate), i18n.ISODay(loc, s.EndDate)))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func teamCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "team",
		Usage: loc.Get("Who I work with: my groups, my projects and their people"),
		Description: loc.Get(
			"Your groups and projects with their member counts, then up to 20 people you share the most of them with.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := noArgs(st, cmd); err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.HomeTeamGetWithResponse(ctx, &api.HomeTeamGetParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Markdown(ctx, res.JSON200, teamText(loc, *res.JSON200))
		},
	}
}

// teamText is the team in Markdown.
func teamText(loc i18n.Locale, t api.HomeTeamOutput) string {
	var b strings.Builder
	members := func(n int64) string { return loc.GetN("%d member", "%d members", int(n), n) }
	if len(t.Groups) > 0 {
		fmt.Fprintf(&b, "## %s\n\n", loc.Get("Groups"))
		for _, g := range t.Groups {
			fmt.Fprintf(&b, "- %s · %s\n", g.Name, members(g.MembersCount))
		}
		b.WriteString("\n")
	}
	if len(t.Projects) > 0 {
		fmt.Fprintf(&b, "## %s\n\n", loc.Get("Projects"))
		for _, p := range t.Projects {
			fmt.Fprintf(&b, "- **%s** %s · %s\n", p.Slug, p.Name, members(p.MembersCount))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "## %s\n\n", loc.Get("People"))
	if len(t.People) == 0 {
		fmt.Fprintf(&b, "%s\n", loc.Get("Nobody yet."))
	}
	for _, m := range t.People {
		fmt.Fprintf(&b, "- %s <%s>\n", refs.MemberName(m), m.Email)
	}
	return b.String()
}

func readFirstCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "read-first",
		Aliases: []string{"rf"},
		Usage:   loc.Get("List the pages I read first"),
		Description: loc.Get(
			"The workspace's pages to read first, then those of your groups, then those of your projects, each list in its order; a page once, at most 100. In interactive mode, Enter opens the selected page, q goes back to the list.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runReadFirst(ctx, st, cmd) },
	}
}

func runReadFirst(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if err := noArgs(st, cmd); err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	res, err := o.c.HomeStartHereGetWithResponse(ctx,
		&api.HomeStartHereGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return st.APIError(o.ws, err)
	}
	pages := res.JSON200.List
	columns := []string{loc.Get("ID"), loc.Get("NAME"), loc.Get("FROM"), loc.Get("UPDATED")}
	rows := make([][]string, len(pages))
	for i, p := range pages {
		rows[i] = []string{p.Id.String(), p.Name, from(loc, p.From), i18n.Day(loc, p.UpdatedAt.Local())}
	}
	if env, views := st.Printer.Views(); views && len(pages) > 0 {
		table := tui.NewTable(env, columns[1:], cellsAfterID(rows)).Title(loc.Get("Read first")).
			OnOpen(func(row int) tea.Cmd {
				return st.Printer.OpenMarkdown(ctx, env, pages[row].Name, o.pageMarkdown(pages[row].Id),
					refs.PicturePrefixes, o.r.Picture)
			}).
			OnPreview(func(row int) tea.Cmd {
				return st.Printer.PrintMarkdown(ctx, env, pages[row].Name, o.pageMarkdown(pages[row].Id),
					refs.PicturePrefixes, o.r.Picture)
			})
		_, err = env.Run(ctx, table)
		if errors.Is(err, tui.ErrAborted) {
			return nil
		}
		return err
	}
	w := st.Printer.List(columns...).Empty(loc.Get("Nothing to read first."))
	for i, p := range pages {
		if err = w.Add(p, rows[i]...); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// cellsAfterID drops the id column of rows: the view opens the page
// rather than showing its id.
func cellsAfterID(rows [][]string) [][]string {
	out := make([][]string, len(rows))
	for i, r := range rows {
		out[i] = r[1:]
	}
	return out
}

// pageMarkdown reads the Markdown of the page id, for OpenMarkdown.
func (o *opened) pageMarkdown(id uuid.UUID) func(ctx context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		page, err := o.r.PageMarkdown(ctx, id)
		return page.Markdown, err
	}
}

// from says whose read-first lists a page is in.
func from(loc i18n.Locale, list []api.DocumentsStartHereFromOutput) string {
	names := make([]string, 0, len(list))
	for _, f := range list {
		switch {
		case f.Kind == api.DocumentsStartHereFromOutputKindWorkspace:
			names = append(names, loc.Get("workspace"))
		case f.Slug != nil:
			names = append(names, *f.Slug)
		case f.Name != nil:
			names = append(names, *f.Name)
		}
	}
	return strings.Join(names, ", ")
}
