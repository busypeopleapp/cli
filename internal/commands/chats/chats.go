// Package chats is bp chats (ch): the channels, groups, topics and direct
// chats of the workspace, their members and bans, and the user's own
// settings for them. Messages are bp messages.
package chats

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command is bp chats.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    "chats",
		Aliases: []string{"ch"},
		Usage:   loc.Get("List and manage the chats: channels, groups, topics and direct chats"),
		Description: loc.Get(
			"A chat is named by the name of its channel, group or topic (general, ch:general or '#general'), by @ and a member for your direct chat with them, by the number of a topic's task, or by its id.",
		),
		Flags:  listFlags(st),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd) },
		Commands: []*cli.Command{
			listCommand(st),
			directoryCommand(st),
			showCommand(st),
			createCommand(st),
			groupCommand(st),
			directCommand(st),
			updateCommand(st),
			deleteCommand(st),
			joinCommand(st),
			leaveCommand(st),
			membersCommand(st),
			bansCommand(st),
			prefsCommand(st),
			notificationsCommand(st),
			readCommand(st),
		},
	}, listCompletion())
}

// The names subcommands share.
const (
	verbList   = "list"
	verbAdd    = "add"
	verbRm     = "rm"
	verbRemove = "remove"
)

// The flags of bp chats.
const (
	flagUnread        = "unread"
	flagKind          = "kind"
	flagHidden        = "hidden"
	flagArchived      = "archived"
	flagName          = "name"
	flagVisibility    = "visibility"
	flagDescription   = "description"
	flagMember        = "member"
	flagMembersInvite = "members-invite"
	flagRole          = "role"
	flagMute          = "mute"
	flagNotify        = "notify"
	flagHide          = "hide"
	flagEmail         = "email"
	flagThread        = "thread"
)

// opened is a session on the workspace.
type opened struct {
	st *app.State
	ws *session.Workspace
	r  *refs.Resolver
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	return &opened{st: st, ws: ws, r: refs.New(st, ws, c)}, nil
}

// openChat opens the session and finds the chat of cmd's only argument,
// asked for when cmd got none in the interactive mode.
func openChat(ctx context.Context, st *app.State, cmd *cli.Command) (*opened, *api.ChatsChatOutput, error) {
	return openPicked(ctx, st, cmd, refs.CompleteChats(st))
}

// openPicked is openChat, the chat picked among the values of values.
func openPicked(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	values complete.Func,
) (*opened, *api.ChatsChatOutput, error) {
	args, err := st.Args(ctx, cmd, app.Field{Title: st.Locale.Get("Chat"), Required: true, Complete: values})
	if err != nil {
		return nil, nil, err
	}
	if len(args) != 1 {
		return nil, nil, usage(st, cmd)
	}
	o, err := open(ctx, st)
	if err != nil {
		return nil, nil, err
	}
	c, err := o.r.Chat(ctx, args[0])
	if err != nil {
		return nil, nil, err
	}
	return o, c, nil
}

// name is the name of c, as bp chats ls gives it.
func (o *opened) name(ctx context.Context, c *api.ChatsChatOutput) string {
	return o.r.ChatNames(ctx, *c)[c.Id]
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// oneOf returns the value of the flag name, refused when it is none of
// values.
func oneOf(st *app.State, cmd *cli.Command, name string, values ...string) (string, error) {
	v := cmd.String(name)
	if slices.Contains(values, v) {
		return v, nil
	}
	return "", app.UsageError{Err: st.Locale.Errorf("--%s takes one of: %s", name, strings.Join(values, ", "))}
}

func yesNo(st *app.State, b bool) string {
	if b {
		return st.Locale.Get("yes")
	}
	return st.Locale.Get("no")
}

func count(n int64) string {
	return strconv.FormatInt(n, 10)
}

// moment is t in local time, empty when nil.
func moment(loc i18n.Locale, t *time.Time) string {
	if t == nil {
		return ""
	}
	return i18n.Moment(loc, t.Local()) //nolint:gosmopolitan // Shown to the user, in their time.
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// personName is the name of id in names, else the id.
func personName(names map[uuid.UUID]string, id uuid.UUID) string {
	if name := names[id]; name != "" {
		return name
	}
	return id.String()
}
