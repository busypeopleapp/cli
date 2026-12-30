package notifications

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// listed is a notification as bp n ls gives it in JSON: the API's, with
// its sentence.
type listed struct {
	api.NotificationsNotificationOutput

	Text string `json:"text"`
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   loc.Get("List my notifications, newest first"),
		Description: loc.Get(
			"In interactive mode, Enter opens what a notification is about (a page, a task) and marks it read, q goes back to the list, and c copies the bp command that shows it.",
		),
		Flags: append([]cli.Flag{
			&cli.BoolFlag{Name: flagUnread, Aliases: []string{"u"}, Usage: loc.Get("only the unread ones")},
		}, app.ListFlags(loc)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd) },
	}
}

func runList(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	opts, err := app.ListOptionsOf(loc, cmd)
	if err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	list, err := o.fetchAll(ctx, st, opts.Options, cmd.Bool(flagUnread))
	if err != nil {
		return err
	}
	if err = o.actorNames(ctx, list); err != nil {
		return err
	}
	items := make([]listed, len(list))
	rows := make([][]string, len(list))
	for i, n := range list {
		items[i] = listed{NotificationsNotificationOutput: n, Text: sentence(loc, n, o.actor(st, n))}
		unread := ""
		if n.ReadAt == nil {
			unread = "•"
		}
		rows[i] = []string{n.Id.String(), unread, i18n.Moment(loc, n.CreatedAt.Local()), items[i].Text}
	}
	columns := []string{loc.Get("ID"), loc.Get("NEW"), loc.Get("WHEN"), loc.Get("WHAT")}
	if env, views := st.Printer.Views(); views && len(items) > 0 {
		return o.view(ctx, st, env, columns, rows, items)
	}
	w := st.Printer.List(columns...).Empty(loc.Get("No notification."))
	for i := range items {
		if err = w.Add(items[i], rows[i]...); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// view shows the notifications in a table whose Enter opens what one is
// about, and marks it read.
func (o *opened) view(
	ctx context.Context,
	st *app.State,
	env tui.Env,
	columns []string,
	rows [][]string,
	items []listed,
) error {
	cells := make([][]string, len(rows))
	for i, r := range rows {
		cells[i] = r[1:]
	}
	// read reads the subject of the notification of row, marking it read.
	read := func(row int) func(ctx context.Context) (string, error) {
		return func(ctx context.Context) (string, error) {
			n := items[row]
			if n.ReadAt == nil {
				if _, err := o.markRead(ctx, st, []uuid.UUID{n.Id}); err == nil {
					now := time.Now()
					items[row].ReadAt = &now // The view waits while it runs.
				}
			}
			return o.subject(ctx, st, n), nil
		}
	}
	table := tui.NewTable(env, columns[1:], cells).Title(st.Locale.Get("Notifications")).
		OnOpen(func(row int) tea.Cmd {
			return st.Printer.OpenMarkdown(ctx, env, items[row].Text, read(row), refs.PicturePrefixes, o.r.Picture)
		}).
		OnPreview(func(row int) tea.Cmd {
			return st.Printer.PrintMarkdown(
				ctx,
				env,
				items[row].Text,
				read(row),
				refs.PicturePrefixes,
				o.r.Picture,
			)
		}).
		Actions(tui.Action{
			Key: key.NewBinding(key.WithKeys("c"), key.WithHelp("c", st.Locale.Get("copy command"))),
			Run: func(row int) tea.Cmd {
				return tui.Copy(env, func() (string, error) { return o.command(ctx, items[row]) })
			},
		})
	_, err := env.Run(ctx, table)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// command is the bp command that shows what n is about; empty when
// nothing does.
func (o *opened) command(ctx context.Context, n listed) (string, error) {
	if task, ok := taskOf(n); ok {
		project, _ := dataID(n.Data, "project")
		res, err := o.c.ProjectsIdTasksTaskIdGetWithResponse(ctx, project, task,
			&api.ProjectsIdTasksTaskIdGetParams{XBusypeopleWorkspace: o.r.Workspace()})
		if err != nil {
			return "", err
		}
		if n.Kind == "task.comment" {
			return fmt.Sprintf("bp t c ls %d", res.JSON200.Number), nil
		}
		return fmt.Sprintf("bp t show %d", res.JSON200.Number), nil
	}
	if project, ok := dataString(n.Data, "project"); ok && n.Kind == "task.assigned" {
		return "bp p show " + project, nil
	}
	if reminder, ok := dataString(n.Data, "reminder"); ok {
		return "bp rem show " + reminder, nil
	}
	if page, ok := dataString(n.Data, "document"); ok {
		return pageCommand(n.Kind, page), nil
	}
	if event, ok := dataString(n.Data, "event"); ok {
		return eventCommand(n, event), nil
	}
	return otherCommand(n), nil
}

// taskOf is the only task n is about; false when it is about none, or
// about several.
func taskOf(n listed) (uuid.UUID, bool) {
	if tasks := dataIDs(n.Data, "tasks"); len(tasks) == 1 {
		return tasks[0], true
	}
	return dataID(n.Data, "task")
}

// pageCommand shows a page notification's subject.
func pageCommand(kind, page string) string {
	switch kind {
	case "document.comment":
		return "bp d comments ls " + page
	case "document.approval":
		return "bp d approvals ls " + page
	}
	return "bp d show " + page
}

// eventCommand shows an event notification's subject.
func eventCommand(n listed, event string) string {
	if n.Kind == "calendar.guest_waiting" || n.Kind == kindBotNotJoined {
		return "bp ev call show " + event
	}
	if occurrence, ok := dataString(n.Data, "occurrence"); ok {
		return fmt.Sprintf("bp ev show %s --occurrence %s", event, occurrence)
	}
	return "bp ev show " + event
}

// otherCommand shows the subject of the other notifications.
func otherCommand(n listed) string {
	integration, _ := dataString(n.Data, "integration")
	switch n.Kind {
	case kindBotNotJoined:
		if chat, ok := dataString(n.Data, "chat"); ok {
			return "bp calls current " + chat
		}
	case "workspace.export_ready":
		if export, ok := dataString(n.Data, "export"); ok {
			return "bp me export download " + export
		}
		return "bp me export ls"
	case "workspace.export_failed":
		return "bp me export ls"
	case "chat.reminder", "reminder":
		return "bp rem ls" // Sent by an older server.
	case "emoji.deleted":
		return "bp wsp emoji ls"
	case "integration.update_pending":
		if integration != "" {
			return "bp int approve " + integration
		}
	case "integration.webhooks_paused":
		if integration != "" {
			return "bp int webhook resume " + integration
		}
	case "integration.manifest_warning", "integration.terms_changed":
		if integration != "" {
			return "bp int show " + integration
		}
	}
	return ""
}

// subject is the Markdown of what n is about: the page or the task it
// names, else its sentence, the start of the description of a reminder, and
// when it happened.
func (o *opened) subject(ctx context.Context, st *app.State, n listed) string {
	markdown, err := o.subjectMarkdown(ctx, n)
	if err != nil {
		return st.Locale.Get("Can't open what it is about: %v", err)
	}
	if markdown == "" {
		return fmt.Sprintf("%s\n\n%s%s\n", n.Text, excerpt(n), i18n.Moment(st.Locale, n.CreatedAt.Local()))
	}
	return markdown
}

// excerpt is the start of the description of the reminder n tells of, a
// paragraph of Markdown that keeps its lines; empty for the others.
func excerpt(n listed) string {
	text, _ := dataString(n.Data, "excerpt")
	if text = strings.TrimSpace(conversation.CleanLines(text)); text == "" {
		return ""
	}
	return strings.ReplaceAll(conversation.Escape(text), "\n", "  \n") + "\n\n"
}

// subjectMarkdown is the Markdown of the page or task n names; empty
// when it names neither.
func (o *opened) subjectMarkdown(ctx context.Context, n listed) (string, error) {
	if task, ok := taskOf(n); ok {
		project, _ := dataID(n.Data, "project")
		res, err := o.c.ProjectsIdTasksTaskIdGetWithResponse(ctx, project, task,
			&api.ProjectsIdTasksTaskIdGetParams{XBusypeopleWorkspace: o.r.Workspace()})
		if err != nil {
			return "", err
		}
		t := res.JSON200
		var b strings.Builder
		fmt.Fprintf(&b, "# #%d %s\n\n", t.Number, t.Name)
		if t.DescriptionDocument != nil {
			page, errPage := o.r.PageMarkdown(ctx, *t.DescriptionDocument)
			if errPage != nil {
				return "", errPage
			}
			b.WriteString(page.Markdown)
		}
		return b.String(), nil
	}
	if page, ok := dataID(n.Data, "document"); ok {
		if n.Kind == "document.reminder" {
			// It may be about a comment, which is not read alone.
			o.r.Locate(ctx, page)
			if p, _ := o.r.Place(page); p.Profile == refs.ProfileComment {
				return "", nil
			}
		}
		text, err := o.r.PageMarkdown(ctx, page)
		return text.Markdown, err
	}
	return "", nil
}
