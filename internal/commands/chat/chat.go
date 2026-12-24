// Package chat is bp chat (c): the full-screen chat client (chatview).
package chat

import (
	"context"
	"errors"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/chatview"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// Command is bp chat.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "chat",
		Aliases:   []string{"c"},
		Usage:     loc.Get("Chat full screen: my chats, their messages and threads, live"),
		ArgsUsage: loc.Get("[chat]"),
		Description: loc.Get(
			"Opens the chat given, or the latest active: general, ch:general, bob@example.com, the number of a topic's task, or an id. Enter sends, Tab completes a name after @ or goes to the chats, Esc goes to the messages, where Enter opens a thread, r replies, + reacts, e edits, d deletes and p pins. For scripts, see bp messages. The messages of private chats (direct chats, groups, private channels) are end-to-end encrypted: this machine reads and sends them once it is one of my devices, see bp e2ee.",
		),
		Action: func(ctx context.Context, cmd *cli.Command) error { return run(ctx, st, cmd) },
	}, complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}})
}

func run(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	if cmd.Args().Len() > 1 {
		return app.UsageError{Err: loc.Errorf("expected arguments: %s", cmd.ArgsUsage)}
	}
	env, views := st.Printer.Views()
	if !views {
		return app.UsageError{Err: loc.Errorf(
			"bp chat needs a terminal: use bp messages ls and bp messages send in scripts",
		)}
	}
	// Files are sent from the view: a session for transfers.
	ws, c, err := st.TransferSession(ctx, "")
	if err != nil {
		return err
	}
	r := refs.New(st, ws, c)
	// Names the user in ws, which BP_TOKEN alone doesn't; without it, the
	// view only doesn't tell their messages apart.
	_, _ = r.Member(ctx, refs.Me)
	var first *api.ChatsChatOutput
	if ref := cmd.Args().First(); ref != "" {
		if first, err = r.Chat(ctx, ref); err != nil {
			return err
		}
	}
	// Asks for the passphrase of the encryption keys, if they have one: the
	// view can't. Without them, it says what private chats need.
	_ = r.Private().Ready(ctx)
	env.Images = st.Printer.ViewImages()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	_, err = env.Run(ctx, chatview.New(ctx, env, conversation.Client{St: st, WS: ws, R: r},
		chatview.Options{Chat: first, Watch: true}))
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}
