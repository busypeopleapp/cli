package messages

import (
	"context"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/when"
)

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the latest messages of a chat, oldest first"),
		ArgsUsage: loc.Get("<chat>"),
		Description: loc.Get(
			"With --since, every message since then, unless --limit is given. The replies of a thread are listed with --thread. --follow then shows the new messages as they come, the replies of every thread too, those changed or deleted again, and the reactions when read in a terminal, until Ctrl+C; for scripts, use it with --jsonl. Listing marks nothing read: see bp chats read.",
		),
		Flags: append([]cli.Flag{
			&cli.StringFlag{
				Name: flagSince,
				Usage: loc.Get(
					"only the messages since this `date`: 2h, 3d, yesterday, 2026-12-01, \"2026-12-01 09:30\"",
				),
			},
			&cli.StringFlag{
				Name: flagThread, Aliases: []string{"t"},
				Usage: loc.Get("the thread of this `message` instead: its number or id"),
			},
			&cli.BoolFlag{
				Name: flagFollow, Aliases: []string{"f"},
				Usage: loc.Get("keeps on showing the messages as they come"),
			},
		}, app.ListFlags(loc)...),
		Action: func(ctx context.Context, cmd *cli.Command) error { return runList(ctx, st, cmd) },
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteChats(st)},
		Flags: map[string]complete.Func{flagThread: refs.CompleteMessages(st, argChat)},
	})
}

func runList(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	opts, err := app.ListOptionsOf(loc, cmd)
	if err != nil {
		return err
	}
	var since time.Time
	if text := cmd.String(flagSince); text != "" {
		if since, err = when.Parse(text, time.Now(), true); err != nil {
			return app.UsageError{
				Err: loc.Errorf("--since %s is not a date: give 2h, 3d, yesterday or 2026-12-01", text),
			}
		}
		opts.All = opts.All || !cmd.IsSet("limit")
	}
	follow := cmd.Bool(flagFollow)
	if follow {
		if err = st.Endless("--" + flagFollow); err != nil {
			return err
		}
	}
	args, err := st.Args(ctx, cmd, chatField(st))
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
	if ref := cmd.String(flagThread); ref != "" {
		m, errThread := o.target(ctx, ref)
		if errThread != nil {
			return errThread
		}
		o.text.Thread = m.root()
	}
	list, err := o.list(ctx, opts.Options, since)
	if err != nil {
		return err
	}
	if err = o.warn(); err != nil {
		return err
	}
	o.know(ctx, list)
	if follow {
		return o.follow(ctx, list)
	}
	return o.print(ctx, list)
}

// list are the messages of the chat, or of the thread shown, opts and
// since ask for; its first message always comes first.
func (o *opened) list(
	ctx context.Context,
	opts paging.Options,
	since time.Time,
) ([]api.ChatsMessageOutput, error) {
	if o.text.Thread == uuid.Nil {
		return o.r.Messages(ctx, o.chat.Id, opts, since)
	}
	thread, err := o.r.Thread(ctx, o.chat.Id, o.text.Thread)
	if err != nil {
		return nil, err
	}
	thread = private.Fold(thread)
	first, replies := thread[:1], thread[1:]
	for len(replies) > 0 && replies[0].CreatedAt.Before(since) {
		replies = replies[1:]
	}
	if !opts.All && len(replies) > opts.Limit {
		replies = replies[len(replies)-opts.Limit:]
	}
	return append(first[:1:1], replies...), nil
}

// reading tells whether messages are printed for reading, in the
// interactive mode, rather than as a list.
func (o *opened) reading() bool {
	return o.st.Printer.Mode() == output.Interactive && !o.st.Quiet
}

// print prints messages, for reading in the interactive mode.
func (o *opened) print(ctx context.Context, list []api.ChatsMessageOutput) error {
	if !o.reading() {
		w := o.rows()
		for i := range list {
			if err := o.add(w, &list[i]); err != nil {
				return err
			}
		}
		return w.Close(ctx)
	}
	if len(list) == 0 {
		return o.st.Printer.Markdown(ctx, list, o.st.Locale.Get("No message."))
	}
	return o.read(ctx, list, nil)
}

// read prints messages for reading, their pictures drawn.
func (o *opened) read(ctx context.Context, list []api.ChatsMessageOutput, head func(i int) string) error {
	return o.st.Printer.MarkdownPictures(ctx, list, o.text.Markdown(list, head), pictures(), o.r.Picture)
}

// pictures are the prefixes of the pictures of messages.
func pictures() []string {
	return append([]string{refs.ShortFilePrefix}, refs.PicturePrefixes...)
}

// rows starts a list of messages.
func (o *opened) rows() *output.ListWriter {
	loc := o.st.Locale
	return o.st.Printer.List(
		loc.Get("ID"), loc.Get("NUMBER"), loc.Get("DATE"), loc.Get("AUTHOR"), loc.Get("MESSAGE"),
	)
}

func (o *opened) add(w *output.ListWriter, m *api.ChatsMessageOutput) error {
	return o.row(w, m, m)
}

// row adds the row of m, raw in the JSON modes.
func (o *opened) row(w *output.ListWriter, raw any, m *api.ChatsMessageOutput) error {
	return w.Add(
		raw,
		m.Id.String(),
		number(m.Seq),
		conversation.Moment(o.st.Locale, m.CreatedAt),
		o.text.Author(m),
		o.text.Line(m, wholeLine),
	)
}

// wholeLine is more characters than any message has.
const wholeLine = 1 << 20
