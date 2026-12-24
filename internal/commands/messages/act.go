package messages

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/private"
)

func deleteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onMessage(st, &cli.Command{
		Name:        "delete",
		Aliases:     []string{"rm"},
		Usage:       loc.Get("Delete a message"),
		ArgsUsage:   loc.Get("<chat> <message>"),
		Description: loc.Get("Yours, or anyone's for an admin of the channel or of the workspace."),
	}, 2, 2, func(ctx context.Context, _ *cli.Command, o *opened, m target) error {
		if err := st.Confirm(ctx, loc.Get("Delete the message %s of %s?", m.ref, o.label)); err != nil {
			return err
		}
		if err := o.calls.Delete(ctx, o.chat.Id, m.id); err != nil {
			return err
		}
		return st.Printer.Message(nil, loc.Get("message %s deleted", m.ref))
	})
}

// reactCommand is bp messages react, or unreact when add is false.
func reactCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{
		Name:      "react",
		Usage:     loc.Get("React to a message with an emoji: one emoji, or :shortcode: of a custom one"),
		ArgsUsage: loc.Get("<chat> <message> <emoji>"),
	}
	if !add {
		cmd.Name, cmd.Usage = "unreact", loc.Get("Take a reaction of yours back from a message")
	}
	return onMessage(st, cmd, 3, 3, func(ctx context.Context, cmd *cli.Command, o *opened, m target) error {
		emoji := cmd.Args().Get(2)
		root, err := o.threadOf(ctx, m)
		if err != nil {
			return err
		}
		if err = o.calls.React(ctx, o.chat, m.id, root, emoji, add); err != nil {
			return err
		}
		if add {
			return st.Printer.Message(nil, loc.Get("%s added to the message %s", emoji, m.ref))
		}
		return st.Printer.Message(nil, loc.Get("%s taken back from the message %s", emoji, m.ref))
	})
}

// threadOf is the first message of the thread m replies in, zero when it is
// no reply. Only the reactions of private chats need it.
func (o *opened) threadOf(ctx context.Context, m target) (uuid.UUID, error) {
	if m.message != nil {
		return deref(m.message.ThreadRoot), nil
	}
	if !private.Is(o.chat) {
		return uuid.Nil, nil
	}
	if _, err := o.r.Message(ctx, o.chat.Id, m.id, m.id); err != nil {
		if code, ok := errors.AsType[*exitcode.Error](err); ok && code.ExitCode() == exitcode.NotFound {
			// A reply too, which no route finds by its id alone.
			return uuid.Nil, exitcode.New(exitcode.NotFound, o.st.Locale.Errorf(
				"no message %s in this chat; name a reply by its number", m.ref))
		}
		return uuid.Nil, err
	}
	return uuid.Nil, nil
}

// pinCommand is bp messages pin, or unpin when add is false.
func pinCommand(st *app.State, add bool) *cli.Command {
	loc := st.Locale
	cmd := &cli.Command{
		Name:      "pin",
		Usage:     loc.Get("Pin a message in its chat, for everyone"),
		ArgsUsage: loc.Get("<chat> <message>"),
	}
	if !add {
		cmd.Name, cmd.Usage = "unpin", loc.Get("Unpin a message")
	}
	return onMessage(st, cmd, 2, 2, func(ctx context.Context, _ *cli.Command, o *opened, m target) error {
		if err := o.calls.Pin(ctx, o.chat.Id, m.id, add); err != nil {
			return err
		}
		if add {
			return st.Printer.Message(nil, loc.Get("message %s pinned", m.ref))
		}
		return st.Printer.Message(nil, loc.Get("message %s unpinned", m.ref))
	})
}
