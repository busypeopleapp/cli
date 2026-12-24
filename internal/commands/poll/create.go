package poll

import (
	"context"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/when"
)

// The flags of bp poll create.
const (
	flagOption      = "option"
	flagMultiple    = "multiple"
	flagAnonymous   = "anonymous"
	flagOpenOptions = "open-options"
	flagCloses      = "closes"
	flagThread      = "thread"
)

func createCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "create",
		Aliases:   []string{"new"},
		Usage:     loc.Get("Create a poll in a chat"),
		ArgsUsage: loc.Get("<chat> <question...>"),
		Description: loc.Get(
			"A poll has 2 to 20 options, one --option each. In interactive mode, bp poll create alone asks for everything. @ada@example.com and @\"Ada Lovelace\" mention a member in the question.",
		),
		// A comma is part of an option.
		DisableSliceFlagSeparator: true,
		Flags: []cli.Flag{
			&cli.StringSliceFlag{
				Name: flagOption, Aliases: []string{"o"}, Usage: loc.Get("an `option` to choose (repeat it)"),
			},
			&cli.BoolFlag{
				Name: flagMultiple, Aliases: []string{"m"}, Usage: loc.Get("lets people choose several options"),
			},
			&cli.BoolFlag{Name: flagAnonymous, Usage: loc.Get("hides who voted")},
			&cli.BoolFlag{Name: flagOpenOptions, Usage: loc.Get("lets those who answer add options")},
			&cli.StringFlag{
				Name: flagCloses,
				Usage: loc.Get(
					"closes the poll at this `time`: in 2h, tomorrow 9:00, 2026-12-24 08:00, or at the end of a day such as friday",
				),
			},
			&cli.StringFlag{
				Name: flagThread, Aliases: []string{"t"},
				Usage: loc.Get("posts it in the thread of this `message`: its number or id"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error { return runCreate(ctx, st, cmd) },
	}, complete.Spec{
		Args:  []complete.Func{refs.CompleteChats(st)},
		Flags: map[string]complete.Func{flagThread: refs.CompleteMessages(st, argChat)},
	})
}

func runCreate(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	yesOrNo := []tui.Option[string]{{Label: loc.Get("No")}, {Label: loc.Get("Yes"), Value: "true"}}
	checkOptions := func(s string) error {
		_, err := conversation.PollOptions(loc, []string{s})
		return err //nolint:wrapcheck // Shown under the field.
	}
	checkCloses := func(s string) error {
		_, err := closing(st, s)
		return err
	}
	args, err := st.Args(
		ctx,
		cmd,
		app.Field{Title: loc.Get("Chat"), Required: true, Complete: refs.CompleteChats(st)},
		app.Field{Title: loc.Get("Question"), Required: true, NewPage: true},
		app.Field{
			Title:    loc.Get("Options, one a line"),
			Flag:     flagOption,
			Required: true,
			Lines:    true,
			Check:    checkOptions,
		},
		app.Field{Title: loc.Get("Several choices"), Flag: flagMultiple, Choices: yesOrNo, NewPage: true},
		app.Field{Title: loc.Get("Hide who voted"), Flag: flagAnonymous, Choices: yesOrNo},
		app.Field{Title: loc.Get("Let people add options"), Flag: flagOpenOptions, Choices: yesOrNo},
		app.Field{
			Title: loc.Get("Closes (optional: in 2h, tomorrow 9:00, friday...)"), Flag: flagCloses, Check: checkCloses,
		},
	)
	if err != nil {
		return err
	}
	if len(args) < 2 {
		return usage(st, cmd)
	}
	question := strings.TrimSpace(strings.Join(args[1:], " "))
	if question == "" {
		return app.UsageError{Err: loc.Errorf("the question is empty: nothing sent")}
	}
	p := conversation.Poll{
		Multiple: cmd.Bool(flagMultiple), Anonymous: cmd.Bool(flagAnonymous), OpenOptions: cmd.Bool(flagOpenOptions),
	}
	if p.Options, err = conversation.PollOptions(loc, cmd.StringSlice(flagOption)); err != nil {
		return err
	}
	if p.ClosesAt, err = closing(st, cmd.String(flagCloses)); err != nil {
		return err
	}
	o, err := open(ctx, st, args[0])
	if err != nil {
		return err
	}
	if err = o.calls.TakesPolls(o.chat, o.label); err != nil {
		return err
	}
	in := api.ChatsPostMessageInput{}
	p.Set(&in)
	if ref := cmd.String(flagThread); ref != "" {
		id, m, errRef := o.r.MessageRef(ctx, o.chat.Id, ref)
		if errRef != nil {
			return errRef
		}
		in.ThreadRoot = &id
		if m != nil && m.ThreadRoot != nil {
			in.ThreadRoot = m.ThreadRoot // A reply: its thread.
		}
	}
	text, nobody, err := o.calls.Named(ctx, question)
	if err != nil {
		return err
	}
	for _, name := range nobody {
		if err = st.Printer.Notice(loc.Get("%s mentions nobody: left as text", name)); err != nil {
			return err
		}
	}
	in.Body = text
	m, err := o.calls.Post(ctx, o.chat, in, nil)
	if err != nil {
		return err
	}
	return st.Printer.Message(m, loc.Get("poll %d created in %s", m.Seq, o.label))
}

// closing is when s closes a poll, nil when it is empty; a day alone counts
// whole.
func closing(st *app.State, s string) (*time.Time, error) {
	if s == "" {
		return nil, nil //nolint:nilnil // No closing date.
	}
	loc := st.Locale
	now := time.Now()
	if location, err := time.LoadLocation(st.Zone); err == nil && st.Zone != "" {
		now = now.In(location)
	}
	t, timed, err := when.Moment(s, now)
	if err != nil {
		return nil, app.UsageError{
			Err: loc.Errorf("%s is not a time: say in 2h, tomorrow 9:00, friday, 17:30 or 2026-12-24 08:00", s),
		}
	}
	if !timed {
		t = t.AddDate(0, 0, 1)
	}
	if !t.After(now) {
		return nil, app.UsageError{Err: loc.Errorf("%s is past", s)}
	}
	return &t, nil
}
