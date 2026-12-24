// Package notifications is bp notifications (n, inbox): the user's inbox,
// its unread count, marking notifications read, and the email digest.
package notifications

import (
	"context"
	"slices"
	"strconv"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command is bp notifications.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "notifications",
		Aliases: []string{"n", "inbox"},
		Usage:   loc.Get("My inbox: what happened that concerns me"),
		Commands: []*cli.Command{
			listCommand(st),
			watchCommand(st),
			countCommand(st),
			readCommand(st),
			emailCommand(st),
		},
	}
}

// The flags of bp notifications.
const (
	flagUnread = "unread"
	flagAll    = "all"
)

// readBatch is how many notifications one call marks read.
const readBatch = 200

// opened is a session with its resolver, and the names of the members
// read so far.
type opened struct {
	ws    *session.Workspace
	r     *refs.Resolver
	c     *api.ClientWithResponses
	names map[uuid.UUID]string
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{ws: ws, r: refs.New(st, ws, c), c: c, names: map[uuid.UUID]string{}}, nil
}

func countCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "count",
		Usage: loc.Get("Count my unread notifications"),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() != 0 {
				return app.UsageError{Err: loc.Errorf("%s takes no argument", cmd.FullName())}
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			res, err := o.c.NotificationsUnreadCountGetWithResponse(ctx,
				&api.NotificationsUnreadCountGetParams{XBusypeopleWorkspace: o.r.Workspace()})
			if err != nil {
				return st.APIError(o.ws, err)
			}
			return st.Printer.Value(res.JSON200, strconv.FormatInt(res.JSON200.Unread, 10))
		},
	}
}

func readCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:      "read",
		Usage:     loc.Get("Mark notifications read"),
		ArgsUsage: loc.Get("[notification id...]"),
		Description: loc.Get(
			"Marks the notifications given read, by their id as bp n ls --json shows it, or all of them with --all.",
		),
		Flags: []cli.Flag{&cli.BoolFlag{Name: flagAll, Usage: loc.Get("marks every notification read")}},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ids, err := readIDs(st, cmd)
			if err != nil {
				return err
			}
			o, err := open(ctx, st)
			if err != nil {
				return err
			}
			n, err := o.markRead(ctx, st, ids)
			if err != nil {
				return err
			}
			return st.Printer.Message(map[string]int64{"read": n},
				loc.GetN("%d notification marked read", "%d notifications marked read", int(n), n))
		},
	}
}

// readIDs are the notifications bp n read marks: those given, or nil for
// all of them with --all.
func readIDs(st *app.State, cmd *cli.Command) ([]uuid.UUID, error) {
	loc := st.Locale
	args := cmd.Args().Slice()
	switch {
	case cmd.Bool(flagAll) && len(args) > 0:
		return nil, app.UsageError{Err: loc.Errorf("give notification ids or --all, not both")}
	case cmd.Bool(flagAll):
		return nil, nil
	case len(args) == 0:
		return nil, app.UsageError{Err: loc.Errorf("give notification ids, or --all to mark them all read")}
	}
	ids := make([]uuid.UUID, 0, len(args))
	for _, a := range args {
		id, err := uuid.Parse(a)
		if err != nil {
			return nil, app.UsageError{Err: loc.Errorf("%s is not a notification id", a)}
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// markRead marks ids read, all of them when nil; returns how many were.
func (o *opened) markRead(ctx context.Context, st *app.State, ids []uuid.UUID) (int64, error) {
	params := &api.NotificationsReadPostParams{XBusypeopleWorkspace: o.r.Workspace()}
	if ids == nil {
		res, err := o.c.NotificationsReadPostWithResponse(ctx, params, api.NotificationsReadInput{})
		if err != nil {
			return 0, st.APIError(o.ws, err)
		}
		return res.JSON200.Read, nil
	}
	var n int64
	for chunk := range slices.Chunk(ids, readBatch) {
		res, err := o.c.NotificationsReadPostWithResponse(ctx, params, api.NotificationsReadInput{Ids: &chunk})
		if err != nil {
			return n, st.APIError(o.ws, err)
		}
		n += res.JSON200.Read
	}
	return n, nil
}

// actorNames reads the names of the actors of list that are not known
// yet.
func (o *opened) actorNames(ctx context.Context, list []api.NotificationsNotificationOutput) error {
	var ids []uuid.UUID
	for _, n := range list {
		if n.Actor != nil {
			ids = append(ids, *n.Actor)
		}
	}
	_, err := o.r.MemberNames(ctx, o.names, ids...)
	return err
}

// actor is the name of who did n.
func (o *opened) actor(st *app.State, n api.NotificationsNotificationOutput) string {
	if guest, ok := dataString(n.Data, "guest", "name"); ok {
		return guest
	}
	if email, ok := dataString(n.Data, "external", "email"); ok {
		return email
	}
	if n.Actor == nil {
		return st.Locale.Get("Someone")
	}
	if name, ok := o.names[*n.Actor]; ok {
		return name
	}
	return st.Locale.Get("Former member")
}

// dataString reads a string in a notification's data, under keys nested
// in that order; false when it is missing or empty.
func dataString(data map[string]any, keys ...string) (string, bool) {
	var v any = data
	for _, k := range keys {
		m, ok := v.(map[string]any)
		if !ok {
			return "", false
		}
		v = m[k]
	}
	s, ok := v.(string)
	return s, ok && s != ""
}

// dataID reads an id in a notification's data.
func dataID(data map[string]any, key string) (uuid.UUID, bool) {
	s, ok := dataString(data, key)
	if !ok {
		return uuid.UUID{}, false
	}
	id, err := uuid.Parse(s)
	return id, err == nil
}

// dataIDs reads a list of ids in a notification's data, those it can.
func dataIDs(data map[string]any, key string) []uuid.UUID {
	list, _ := data[key].([]any)
	var ids []uuid.UUID
	for _, v := range list {
		s, _ := v.(string)
		if id, err := uuid.Parse(s); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// fetchAll reads the notifications opts asks for, newest first.
func (o *opened) fetchAll(
	ctx context.Context,
	st *app.State,
	opts paging.Options,
	unread bool,
) ([]api.NotificationsNotificationOutput, error) {
	params := api.NotificationsGetParams{XBusypeopleWorkspace: o.r.Workspace()}
	if unread {
		params.Unread = new(true)
	}
	var list []api.NotificationsNotificationOutput
	err := paging.Fetch(ctx, opts,
		func(ctx context.Context, rng string) (paging.Page[api.NotificationsNotificationOutput], error) {
			params.Range = &rng
			return o.page(ctx, &params)
		},
		func(n api.NotificationsNotificationOutput) error {
			list = append(list, n)
			return nil
		})
	if err != nil {
		return nil, st.APIError(o.ws, err)
	}
	return list, nil
}

// page reads the notifications params asks for.
func (o *opened) page(
	ctx context.Context,
	params *api.NotificationsGetParams,
) (paging.Page[api.NotificationsNotificationOutput], error) {
	res, err := o.c.NotificationsGetWithResponse(ctx, params)
	if err != nil {
		return paging.Page[api.NotificationsNotificationOutput]{}, err //nolint:wrapcheck // Told by st.APIError.
	}
	return paging.Page[api.NotificationsNotificationOutput]{
		Items:        paging.Body(res.JSON200, res.JSON206).List,
		ContentRange: res.HTTPResponse.Header.Get("Content-Range"),
	}, nil
}
