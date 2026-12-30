// Package calls is bp calls: the calls of the chats, who is in them and
// their guests and bots, and the images shown behind people on video. Taking part in
// a call is for the apps.
package calls

import (
	"context"
	"slices"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/callbots"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command is bp calls.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "calls",
		Usage: loc.Get("See the calls of the chats, end them, invite guests and bots"),
		Description: loc.Get(
			"A chat is named as bp chats does: general, ch:general, the number of a topic's task, or its id. Starting and joining a call is done in the apps.",
		),
		Commands: []*cli.Command{
			listCommand(st),
			currentCommand(st),
			endCommand(st),
			guestsCommand(st),
			botsCommand(st),
			backgroundsCommand(st),
		},
	}
}

// verbList names the commands that list.
const verbList = "list"

// callsPage is the most calls the server gives at once.
const callsPage = 100

// opened is a session on the workspace, and the chat a command is about.
type opened struct {
	st    *app.State
	ws    *session.Workspace
	r     *refs.Resolver
	chat  *api.ChatsChatOutput
	label string
}

// call is a call, its people named.
type call struct {
	api.CallsrestCallOutput

	StartedByName string `json:"started_by_name,omitempty"`
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{st: st, ws: ws, r: refs.New(st, ws, c)}, nil
}

// openChat is open, on the chat ref names.
func openChat(ctx context.Context, st *app.State, ref string) (*opened, error) {
	o, err := open(ctx, st)
	if err != nil {
		return nil, err
	}
	if o.chat, err = o.r.Chat(ctx, ref); err != nil {
		return nil, err
	}
	o.label = o.r.ChatNames(ctx, *o.chat)[o.chat.Id]
	return o, nil
}

// onChat completes cmd, whose only argument is a chat, asked for without it
// in the interactive mode, and gives it to run.
func onChat(
	st *app.State,
	cmd *cli.Command,
	run func(ctx context.Context, cmd *cli.Command, o *opened) error,
) *cli.Command {
	cmd.ArgsUsage = st.Locale.Get("<chat>")
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		args, err := st.Args(ctx, cmd,
			app.Field{Title: st.Locale.Get("Chat"), Required: true, Complete: refs.CompleteChats(st)})
		if err != nil {
			return err
		}
		if len(args) != 1 {
			return usage(st, cmd)
		}
		o, err := openChat(ctx, st, args[0])
		if err != nil {
			return err
		}
		return run(ctx, cmd, o)
	}
	return complete.Set(cmd, complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}})
}

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onChat(st, &cli.Command{
		Name:    verbList,
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the calls of a chat, the latest first"),
		Flags:   app.ListFlags(loc),
	}, func(ctx context.Context, cmd *cli.Command, o *opened) error {
		opts, err := app.ListOptionsOf(loc, cmd)
		if err != nil {
			return err
		}
		list, err := o.calls(ctx, opts.Options)
		if err != nil {
			return err
		}
		w := st.Printer.List(
			loc.Get("ID"), loc.Get("STARTED"), loc.Get("LASTED"), loc.Get("KIND"), loc.Get("BY"), loc.Get("PEOPLE"),
			loc.Get("ENDED"),
		).Empty(loc.Get("No call."))
		for i := range list {
			c := &list[i]
			lasted := loc.Get("going on")
			if c.EndedAt != nil {
				lasted = c.EndedAt.Sub(c.StartedAt).Round(time.Second).String()
			}
			if err = w.Add(c, c.Id.String(), conversation.Moment(loc, c.StartedAt), lasted, string(c.Kind),
				c.StartedByName, strings.Join(names(c, false), ", "), deref(c.EndReason)); err != nil {
				return err
			}
		}
		return w.Close(ctx)
	})
}

func currentCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onChat(st, &cli.Command{
		Name:        "current",
		Usage:       loc.Get("Show the call going on in a chat, and who is in it"),
		Description: loc.Get("Exit code 4 when there is none."),
	}, func(ctx context.Context, _ *cli.Command, o *opened) error {
		c, err := o.current(ctx)
		if err != nil {
			return err
		}
		fields := []output.Field{
			{Label: loc.Get("Call"), Value: c.Id.String()},
			{Label: loc.Get("Chat"), Value: o.label},
			{Label: loc.Get("Kind"), Value: string(c.Kind)},
			{Label: loc.Get("Started"), Value: conversation.Moment(loc, c.StartedAt)},
			{Label: loc.Get("By"), Value: c.StartedByName},
			{Label: loc.Get("In it"), Value: strings.Join(names(c, true), ", ")},
		}
		if len(c.Bots) > 0 {
			fields = append(fields, output.Field{Label: loc.Get("Bots"), Value: callbots.Names(loc, c.Bots)})
		}
		return st.Printer.Object(c, fields)
	})
}

func endCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onChat(st, &cli.Command{
		Name:  "end",
		Usage: loc.Get("End the call going on in a chat, for everyone"),
		Description: loc.Get(
			"For who started it, and the admins of the chat and of the workspace. Asks first (--yes in scripts).",
		),
	}, func(ctx context.Context, _ *cli.Command, o *opened) error {
		c, err := o.current(ctx)
		if err != nil {
			return err
		}
		n := len(names(c, true))
		if err = st.Confirm(ctx, loc.GetN(
			"End the call of %s, with %d person in it?", "End the call of %s, with %d people in it?", n, o.label, n,
		)); err != nil {
			return err
		}
		if _, err = o.r.Client().ChatsIdCallsCallIdEndPostWithResponse(ctx, o.chat.Id, c.Id,
			&api.ChatsIdCallsCallIdEndPostParams{XBusypeopleWorkspace: o.r.Workspace()}); err != nil {
			return st.APIError(o.ws, err)
		}
		return st.Printer.Message(c, loc.Get("the call of %s is over", o.label))
	})
}

// calls are the latest calls of the chat.
func (o *opened) calls(ctx context.Context, opts paging.Options) ([]call, error) {
	var list []call
	for {
		size := callsPage
		if !opts.All {
			size = min(size, opts.Limit-len(list))
		}
		if size <= 0 {
			break
		}
		res, err := o.r.Client().ChatsIdCallsGetWithResponse(ctx, o.chat.Id, &api.ChatsIdCallsGetParams{
			XBusypeopleWorkspace: o.r.Workspace(), Offset: new(int32(len(list))), Limit: new(int32(size)),
		})
		if err != nil {
			return nil, o.st.APIError(o.ws, err)
		}
		for _, c := range res.JSON200.List {
			list = append(list, call{CallsrestCallOutput: c})
		}
		if len(res.JSON200.List) < size {
			break
		}
	}
	o.name(ctx, list)
	return list, nil
}

// current is the call going on in the chat; none is an error.
func (o *opened) current(ctx context.Context) (*call, error) {
	res, err := o.r.Client().ChatsIdCallsCurrentGetWithResponse(ctx, o.chat.Id,
		&api.ChatsIdCallsCurrentGetParams{XBusypeopleWorkspace: o.r.Workspace()})
	if err != nil {
		return nil, o.st.APIError(o.ws, err)
	}
	if res.JSON200 == nil {
		return nil, exitcode.New(exitcode.NotFound, o.st.Locale.Errorf("no call is going on in %s", o.label))
	}
	list := []call{{CallsrestCallOutput: *res.JSON200}}
	o.name(ctx, list)
	return &list[0], nil
}

// name names the people of calls, the guests having given theirs.
func (o *opened) name(ctx context.Context, list []call) {
	var ids []uuid.UUID
	for i := range list {
		if by := list[i].StartedBy; by != nil {
			ids = append(ids, *by)
		}
		for _, p := range list[i].Participants {
			if !p.External {
				ids = append(ids, p.User)
			}
		}
	}
	// Without their names, people show as their ids.
	known, _ := o.r.MemberNames(ctx, nil, ids...)
	named := func(id uuid.UUID) string {
		if name := known[id]; name != "" {
			return name
		}
		return id.String()
	}
	for i := range list {
		if by := list[i].StartedBy; by != nil {
			list[i].StartedByName = named(*by)
		}
		people := list[i].Participants
		for j := range people {
			if p := &people[j]; !p.External {
				p.Name = new(named(p.User))
			}
		}
	}
}

// names are the people of c, once each whatever their devices; only those
// still in it when still.
func names(c *call, still bool) []string {
	var ids []uuid.UUID
	var list []string
	for _, p := range c.Participants {
		if (still && p.LeftAt != nil) || slices.Contains(ids, p.User) {
			continue
		}
		ids = append(ids, p.User)
		name := deref(p.Name)
		if name == "" {
			name = p.User.String()
		}
		list = append(list, name)
	}
	return list
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
