package messages

import (
	"context"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
)

func sendCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "send",
		Aliases:   []string{"s"},
		Usage:     loc.Get("Send a message to a chat, with files"),
		ArgsUsage: loc.Get("<chat> [text...]"),
		Description: loc.Get(
			"The text is Markdown: the arguments after the chat, data piped to it (make test | bp messages send general), --body, --body-file or the editor, which opens without them in interactive mode. @ada@example.com and @\"Ada Lovelace\" mention a member, @channel everyone in the chat, @here those online. --thread replies in the thread of a message, --reply-to quotes one.",
		),
		// A comma is part of a file's name.
		DisableSliceFlagSeparator: true,
		Flags: append([]cli.Flag{
			&cli.StringSliceFlag{
				Name: flagAttach, Aliases: []string{"a"}, TakesFile: true,
				Usage: loc.Get("attaches this `file` (repeat it); - is stdin"),
			},
			&cli.StringFlag{
				Name: flagThread, Aliases: []string{"t"},
				Usage: loc.Get("replies in the thread of this `message`: its number or id"),
			},
			&cli.StringFlag{
				Name: flagReplyTo, Aliases: []string{"r"},
				Usage: loc.Get("quotes this `message`: its number or id"),
			},
		}, richtext.Flags(st)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runSend(ctx, st, cmd) },
	}, complete.Spec{
		Args: []complete.Func{refs.CompleteChats(st)},
		Flags: map[string]complete.Func{
			flagThread: refs.CompleteMessages(st, argChat), flagReplyTo: refs.CompleteMessages(st, argChat),
		},
	})
}

func runSend(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	attached := cmd.StringSlice(flagAttach)
	args, err := st.Args(ctx, cmd, chatField(st), app.Field{
		Title: loc.Get("Message"), Required: len(attached) == 0, Long: true,
		Skip: richtext.Given,
	})
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return usage(st, cmd)
	}
	o, err := openChat(ctx, st, args[0])
	if err != nil {
		return err
	}
	in := api.ChatsPostMessageInput{}
	if ref := cmd.String(flagThread); ref != "" {
		m, errRef := o.target(ctx, ref)
		if errRef != nil {
			return errRef
		}
		in.ThreadRoot = new(m.root())
	}
	if ref := cmd.String(flagReplyTo); ref != "" {
		m, errRef := o.target(ctx, ref)
		if errRef != nil {
			return errRef
		}
		in.ReplyTo = &m.id
	}
	text, err := textOf(ctx, st, cmd, args[1:], "", len(attached) > 0)
	if err != nil {
		return err
	}
	if in.Body, err = o.named(ctx, text); err != nil {
		return err
	}
	m, err := o.calls.Post(ctx, o.chat, in, attached)
	if err != nil {
		return err
	}
	return st.Printer.Message(m, loc.Get("message %d sent to %s", m.Seq, o.label))
}

func editCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onMessage(st, &cli.Command{
		Name:      "edit",
		Aliases:   []string{"e"},
		Usage:     loc.Get("Change a message of yours"),
		ArgsUsage: loc.Get("<chat> <message> [text...]"),
		Description: loc.Get(
			"The new text comes from the arguments, data piped to it, --body, --body-file or the editor, opened on the message; without them, the editor opens in interactive mode.",
		),
		Flags: richtext.Flags(st),
	}, 2, -1, func(ctx context.Context, cmd *cli.Command, o *opened, m target) error {
		history, err := o.history(ctx, m.id)
		if err != nil {
			return err
		}
		current := deref(history.Message.Body)
		text, err := textOf(ctx, st, cmd, cmd.Args().Slice()[2:], current, false)
		if err != nil {
			return err
		}
		if text, err = o.named(ctx, text); err != nil {
			return err
		}
		if strings.TrimSpace(text) == strings.TrimSpace(current) {
			return st.Printer.Message(history.Message, loc.Get("message %s unchanged", m.ref))
		}
		changed, err := o.calls.Edit(ctx, o.chat, m.id, text)
		if err != nil {
			return err
		}
		return st.Printer.Message(changed, loc.Get("message %s changed", m.ref))
	})
}

// textOf is the text of a message: words, else the rich text flags, else
// what is piped to bp, else the editor, opened on current, in interactive
// mode. It may be empty only when optional, for a message with files: stdin
// is then read only when the flags say so.
func textOf(
	ctx context.Context,
	st *app.State,
	cmd *cli.Command,
	words []string,
	current string,
	optional bool,
) (string, error) {
	loc := st.Locale
	text, given, err := richtext.Read(ctx, st, cmd, current)
	if err != nil {
		return "", err
	}
	_, views := st.Printer.Views()
	switch {
	case given && len(words) > 0:
		return "", app.UsageError{Err: loc.Errorf("give the text once: as arguments, or with a flag")}
	case given:
	case len(words) > 0:
		text = strings.Join(words, " ")
	case optional:
		return "", nil
	case richtext.Piped(st.Stdin):
		text, err = richtext.ReadStdin(st)
	case views:
		text, err = richtext.Edit(ctx, st, current)
	default:
		return "", app.UsageError{Err: loc.Errorf(
			"give the text after the chat, on stdin, or with --body, --body-file or --editor",
		)}
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" && !optional {
		return "", app.UsageError{Err: loc.Errorf("the message is empty: nothing sent")}
	}
	return strings.TrimRight(text, "\n"), nil
}

// named writes the members text names as the server reads mentions. Who
// nobody is stays as typed, and is told.
func (o *opened) named(ctx context.Context, text string) (string, error) {
	text, nobody, err := o.calls.Named(ctx, text)
	if err != nil {
		return "", err
	}
	for _, name := range nobody {
		if err = o.st.Printer.Notice(o.st.Locale.Get("%s mentions nobody: left as text", name)); err != nil {
			return "", err
		}
	}
	return text, nil
}
