// Package poll is bp poll: the polls of the chats, created, voted on, shown
// with who chose what, and closed. A poll is a message of its chat: bp
// messages lists, deletes and pins it as any other.
package poll

import (
	"context"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/refs"
)

// Command is bp poll.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:  "poll",
		Usage: loc.Get("Create polls in the chats, vote on them and close them"),
		Description: loc.Get(
			"A chat is named as bp chats does: general, ch:general, the number of a topic's task, or its id. A poll is a message of its chat, named by its number there, as bp messages ls shows it, or by its id; its options, by their text or their number.",
		),
		Commands: []*cli.Command{
			createCommand(st),
			showCommand(st),
			voteCommand(st),
			retractCommand(st),
			addOptionCommand(st),
			closeCommand(st),
		},
	}
}

// opened is a session on the workspace, and the chat a command is about.
type opened struct {
	st    *app.State
	r     *refs.Resolver
	calls conversation.Client
	chat  *api.ChatsChatOutput
	label string
}

func open(ctx context.Context, st *app.State, chat string) (*opened, error) {
	ws, c, err := st.Session(ctx, "")
	if err != nil {
		return nil, err
	}
	r := refs.New(st, ws, c)
	o := &opened{st: st, r: r, calls: conversation.Client{St: st, WS: ws, R: r}}
	if o.chat, err = o.r.Chat(ctx, chat); err != nil {
		return nil, err
	}
	o.label = o.r.ChatNames(ctx, *o.chat)[o.chat.Id]
	return o, nil
}

// poll reads the poll ref names, with the user's votes; live refuses one
// that is closed.
func (o *opened) poll(ctx context.Context, ref string, live bool) (*api.ChatsMessageOutput, error) {
	loc := o.st.Locale
	id, m, err := o.r.MessageRef(ctx, o.chat.Id, ref)
	if err != nil {
		return nil, err
	}
	root := id
	if m != nil && m.ThreadRoot != nil {
		root = *m.ThreadRoot
	}
	if m, err = o.r.Message(ctx, o.chat.Id, root, id); err != nil {
		return nil, err
	}
	switch {
	case m.Poll == nil:
		return nil, app.UsageError{Err: loc.Errorf("the message %s of %s is not a poll", ref, o.label)}
	case live && m.Poll.Closed:
		return nil, loc.Errorf("the poll %s of %s is closed", ref, o.label)
	}
	return m, nil
}

// onPoll completes cmd, whose arguments start with <chat> <poll>, between
// least and most of them (no most when -1), and gives run the poll; live
// takes only one that is not closed.
func onPoll(
	st *app.State,
	cmd *cli.Command,
	least, most int,
	live bool,
	run func(ctx context.Context, cmd *cli.Command, o *opened, m *api.ChatsMessageOutput) error,
) *cli.Command {
	cmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		n := cmd.Args().Len()
		if n < least || (most >= 0 && n > most) {
			return usage(st, cmd)
		}
		o, err := open(ctx, st, cmd.Args().First())
		if err != nil {
			return err
		}
		m, err := o.poll(ctx, cmd.Args().Get(1), live)
		if err != nil {
			return err
		}
		return run(ctx, cmd, o, m)
	}
	return complete.Set(cmd, complete.Spec{
		Args: []complete.Func{refs.CompleteChats(st), refs.CompletePolls(st, argChat, live)},
	})
}

// argChat is the chat of a command whose first argument it is.
func argChat(cmd *cli.Command) string {
	return cmd.Args().First()
}

// usage is the error of a command given the wrong arguments.
func usage(st *app.State, cmd *cli.Command) error {
	return app.UsageError{Err: st.Locale.Errorf("expected arguments: %s", cmd.ArgsUsage)}
}

// voters are the members who voted on m, when it says.
func voters(m *api.ChatsMessageOutput) []uuid.UUID {
	var ids []uuid.UUID
	for _, option := range m.Poll.Options {
		if option.Voters != nil {
			ids = append(ids, *option.Voters...)
		}
	}
	return ids
}
