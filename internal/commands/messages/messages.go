// Package messages is bp messages (msg): the messages of a chat, listed and
// followed as they come, sent with files, changed, deleted, pinned and
// reacted to, the buttons of bots used, and searched. The chats themselves are bp chats.
package messages

import (
	"cmp"
	"context"
	"strconv"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/session"
)

// Command is bp messages.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "messages",
		Aliases: []string{"msg"},
		Usage:   loc.Get("Read, follow, send and search the messages of the chats"),
		Description: loc.Get(
			"A chat is named as bp chats does: general, ch:general, the number of a topic's task, or its id. A message is named by its number in the chat, as bp messages ls shows it, or by its id. The messages of private chats (direct chats, groups, private channels) are end-to-end encrypted: this machine reads them once it is one of my devices, see bp e2ee.",
		),
		Commands: []*cli.Command{
			listCommand(st),
			sendCommand(st),
			editCommand(st),
			deleteCommand(st),
			historyCommand(st),
			actCommand(st),
			reactCommand(st, true),
			reactCommand(st, false),
			pinCommand(st, true),
			pinCommand(st, false),
			pinsCommand(st),
			searchCommand(st),
		},
	}
}

// The flags of bp messages.
const (
	flagSince   = "since"
	flagThread  = "thread"
	flagFollow  = "follow"
	flagAttach  = "attach"
	flagReplyTo = "reply-to"
	flagChat    = "chat"
	flagFrom    = "from"
)

// opened is a session on the workspace, for transfers of any length, and
// what a command reads there: a chat, and the names of people.
type opened struct {
	st    *app.State
	ws    *session.Workspace
	r     *refs.Resolver
	chat  *api.ChatsChatOutput
	label string
	text  *conversation.Text
	// calls changes the messages.
	calls conversation.Client
	// trouble is why the encryption of the chat could not be brought up to
	// date.
	trouble error
}

func open(ctx context.Context, st *app.State) (*opened, error) {
	ws, c, err := st.TransferSession(ctx, "")
	if err != nil {
		return nil, err
	}
	st.Printer.KeepBreaks()
	r := refs.New(st, ws, c)
	text := conversation.NewText(st.Locale)
	text.Bot = r.Bot
	return &opened{
		st: st, ws: ws, r: r,
		text: text, calls: conversation.Client{St: st, WS: ws, R: r},
	}, nil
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
	// Told by warn to those who read; who writes meets it again.
	o.trouble = o.r.Private().Follow(ctx, o.chat)
	return o, nil
}

// know reads the names of the people messages show, and of more.
func (o *opened) know(ctx context.Context, messages []api.ChatsMessageOutput, more ...uuid.UUID) {
	// Without their names, people show as their ids.
	o.text.Names, _ = o.r.MemberNames(ctx, o.text.Names, append(conversation.People(messages...), more...)...)
	o.administer(ctx, messages...)
}

// warn says why messages of a private chat are not readable.
func (o *opened) warn() error {
	if err := cmp.Or(o.trouble, o.r.Private().Problem()); err != nil {
		return o.st.Printer.Notice(err.Error())
	}
	return nil
}

// apiError is st.APIError, for the workspace.
func (o *opened) apiError(err error) error {
	return o.st.APIError(o.ws, err)
}

// chatField asks for the chat of a command run without arguments.
func chatField(st *app.State) app.Field {
	return app.Field{Title: st.Locale.Get("Chat"), Required: true, Complete: refs.CompleteChats(st)}
}

// onMessage completes cmd, a command about one message of a chat, whose
// arguments start with <chat> <message>, between least and most of them (no
// most when -1), and gives them to run.
func onMessage(
	st *app.State,
	cmd *cli.Command,
	least, most int,
	run func(ctx context.Context, cmd *cli.Command, o *opened, m target) error,
) *cli.Command {
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		n := cmd.Args().Len()
		if n < least || (most >= 0 && n > most) {
			return usage(st, cmd)
		}
		o, err := openChat(ctx, st, cmd.Args().First())
		if err != nil {
			return err
		}
		m, err := o.target(ctx, cmd.Args().Get(1))
		if err != nil {
			return err
		}
		return run(ctx, cmd, o, m)
	}
	return complete.Set(
		cmd,
		complete.Spec{Args: []complete.Func{refs.CompleteChats(st), refs.CompleteMessages(st, argChat)}},
	)
}

// target is the message a reference names.
type target struct {
	id uuid.UUID
	// ref is how the user named it.
	ref string
	// message is nil when an id names it.
	message *api.ChatsMessageOutput
}

func (o *opened) target(ctx context.Context, ref string) (target, error) {
	id, m, err := o.r.MessageRef(ctx, o.chat.Id, ref)
	return target{id: id, ref: ref, message: m}, err
}

// root is the message whose thread t is in: t itself, unless it is a reply.
func (t target) root() uuid.UUID {
	if t.message != nil && t.message.ThreadRoot != nil {
		return *t.message.ThreadRoot
	}
	return t.id
}

// argChat is the chat of a command whose first argument it is.
func argChat(cmd *cli.Command) string {
	return cmd.Args().First()
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

func number(n int64) string {
	return strconv.FormatInt(n, 10)
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
