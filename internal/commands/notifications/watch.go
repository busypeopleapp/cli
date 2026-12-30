package notifications

import (
	"context"
	"slices"
	"time"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/realtime"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/live"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
)

// lateness is how much older than one already listed a new notification
// may be: a slower change of the server shows after a later one.
const lateness = time.Minute

func watchCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "watch",
		Aliases: []string{"w"},
		Usage:   loc.Get("Print my new notifications as they come"),
		Description: loc.Get(
			"Until Ctrl+C, the oldest first; those already there are left to bp n ls. Watching marks nothing read. For scripts, use it with --jsonl.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runWatch(ctx, st, cmd) },
	}
}

func runWatch(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() != 0 {
		return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
	}
	if err := st.Endless(cmd.FullName()); err != nil {
		return err
	}
	o, err := open(ctx, st)
	if err != nil {
		return err
	}
	w := &watcher{
		o: o, st: st, seen: map[uuid.UUID]bool{},
		rows: st.Printer.List(loc.Get("ID"), loc.Get("WHEN"), loc.Get("WHAT")).Live(),
	}
	l := live.Watcher{
		APIURL: o.ws.APIURL, Client: o.c, HTTP: st.HTTP,
		Match: func(f realtime.Frame) bool {
			return f.Type == realtime.FrameNotification && f.Workspace == o.ws.ID
		},
		Read: w.read,
	}
	return l.Run(ctx)
}

// watcher prints the notifications that come after it started.
type watcher struct {
	o       *opened
	st      *app.State
	rows    *output.ListWriter
	started bool
	// since is when the newest notification was made as it started, less
	// lateness: older ones are never new. seen are those listed so far.
	since time.Time
	seen  map[uuid.UUID]bool
}

// read prints the notifications that came since the last read; the first
// one only takes note of those already there.
func (w *watcher) read(ctx context.Context) error {
	if !w.started {
		return w.start(ctx)
	}
	list, err := w.unseen(ctx)
	if err != nil {
		return err
	}
	if err = w.o.actorNames(ctx, list); err != nil {
		return err
	}
	slices.Reverse(list) // The server lists the newest first.
	for _, n := range list {
		item := listed{NotificationsNotificationOutput: n, Text: sentence(w.st.Locale, n, w.o.actor(w.st, n))}
		if err = w.rows.Add(
			item,
			n.Id.String(),
			i18n.Moment(w.st.Locale, n.CreatedAt.Local()),
			item.Text,
		); err != nil {
			return err
		}
		w.seen[n.Id] = true
	}
	return nil
}

func (w *watcher) start(ctx context.Context) error {
	list, _, err := w.page(ctx, 0)
	if err != nil {
		return err
	}
	for i, n := range list {
		if i == 0 {
			w.since = n.CreatedAt.Add(-lateness)
		}
		w.seen[n.Id] = true
	}
	w.started = true
	return w.st.Waiting(w.st.Locale.Get("Waiting for new notifications, until Ctrl+C."))
}

// unseen reads the notifications not seen yet, the newest first: page
// after page until one holds a notification seen, or too old to be new.
func (w *watcher) unseen(ctx context.Context) ([]api.NotificationsNotificationOutput, error) {
	var list []api.NotificationsNotificationOutput
	read := map[uuid.UUID]bool{} // One that comes meanwhile shifts the pages.
	for start := 0; ; start += paging.MaxPageSize {
		page, more, err := w.page(ctx, start)
		if err != nil {
			return nil, err
		}
		for _, n := range page {
			if w.seen[n.Id] || n.CreatedAt.Before(w.since) {
				more = false
				continue
			}
			if !read[n.Id] {
				read[n.Id] = true
				list = append(list, n)
			}
		}
		if !more {
			return list, nil
		}
	}
}

// page reads the notifications from the start-th, and tells whether there
// are more.
func (w *watcher) page(ctx context.Context, start int) ([]api.NotificationsNotificationOutput, bool, error) {
	rng := paging.Range(start, paging.MaxPageSize)
	page, err := w.o.page(ctx, &api.NotificationsGetParams{XBusypeopleWorkspace: w.o.r.Workspace(), Range: &rng})
	if err != nil {
		return nil, false, w.st.APIError(w.o.ws, err)
	}
	cr, partial := paging.ParseContentRange(page.ContentRange)
	return page.Items, partial && len(page.Items) > 0 && cr.End+1 < cr.Total, nil
}
