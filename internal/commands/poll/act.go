package poll

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onPoll(st, &cli.Command{
		Name:        "show",
		Aliases:     []string{"s"},
		Usage:       loc.Get("Show a poll: its options, their votes and who gave them"),
		ArgsUsage:   loc.Get("<chat> <poll>"),
		Description: loc.Get("✓ marks what I chose. An anonymous poll doesn't say who voted."),
	}, 2, 2, false, func(ctx context.Context, _ *cli.Command, o *opened, m *api.ChatsMessageOutput) error {
		text := conversation.NewText(loc)
		text.Voters = true
		// Without their names, people show as their ids.
		text.Names, _ = o.r.MemberNames(ctx, text.Names, append(conversation.People(*m), voters(m)...)...)
		st.Printer.KeepBreaks()
		return st.Printer.Markdown(ctx, m, text.Markdown([]api.ChatsMessageOutput{*m}, nil))
	})
}

func voteCommand(st *app.State) *cli.Command {
	loc := st.Locale
	cmd := onPoll(st, &cli.Command{
		Name:      "vote",
		Aliases:   []string{"v"},
		Usage:     loc.Get("Vote on a poll, in place of my votes there"),
		ArgsUsage: loc.Get("<chat> <poll> [option...]"),
		Description: loc.Get(
			"An option is its text, or its number as bp poll show gives it; several only when the poll takes them. Without one, bp asks in interactive mode.",
		),
	}, 2, -1, true, func(ctx context.Context, cmd *cli.Command, o *opened, m *api.ChatsMessageOutput) error {
		choices, err := conversation.Choices(loc, m, cmd.Args().Slice()[2:])
		if err != nil {
			return err
		}
		if len(choices) == 0 {
			env, ok := st.Printer.Views()
			if !ok {
				return usage(st, cmd)
			}
			if choices, err = o.pick(ctx, env, m); err != nil {
				return err
			}
		}
		if len(choices) == 0 {
			return app.UsageError{Err: loc.Errorf("nothing chosen: bp poll retract takes your votes back")}
		}
		if err = o.calls.Vote(ctx, o.chat.Id, m.Id, choices); err != nil {
			return err
		}
		texts := make([]string, len(choices))
		for i, choice := range choices {
			texts[i] = m.Poll.Options[choice].Text
		}
		return st.Printer.Message(nil, loc.Get("voted on the poll %d: %s", m.Seq, strings.Join(texts, ", ")))
	})
	return complete.Set(cmd, complete.Spec{
		Args: []complete.Func{refs.CompleteChats(st), refs.CompletePolls(st, argChat, true)},
		Rest: completeOptions(st),
	})
}

func retractCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onPoll(st, &cli.Command{
		Name:      "retract",
		Usage:     loc.Get("Take my votes on a poll back"),
		ArgsUsage: loc.Get("<chat> <poll>"),
	}, 2, 2, true, func(ctx context.Context, _ *cli.Command, o *opened, m *api.ChatsMessageOutput) error {
		if err := o.calls.Vote(ctx, o.chat.Id, m.Id, nil); err != nil {
			return err
		}
		return st.Printer.Message(nil, loc.Get("votes taken back from the poll %d", m.Seq))
	})
}

func addOptionCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onPoll(st, &cli.Command{
		Name:        "add-option",
		Aliases:     []string{"add"},
		Usage:       loc.Get("Add an option to a poll whose author lets people do so"),
		ArgsUsage:   loc.Get("<chat> <poll> <text...>"),
		Description: loc.Get("The option goes last; adding it doesn't vote for it."),
	}, 3, -1, true, func(ctx context.Context, cmd *cli.Command, o *opened, m *api.ChatsMessageOutput) error {
		if !m.Poll.OpenOptions {
			return loc.Errorf("the author of the poll %d doesn't let others add options", m.Seq)
		}
		added, err := o.calls.AddOption(ctx, o.chat.Id, m.Id, strings.Join(cmd.Args().Slice()[2:], " "))
		if err != nil {
			return err
		}
		return st.Printer.Message(
			added,
			loc.Get("option %d added to the poll %d: %s", added.Index+1, m.Seq, added.Text),
		)
	})
}

func closeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return onPoll(st, &cli.Command{
		Name:      "close",
		Usage:     loc.Get("Close a poll: nobody votes on it any more"),
		ArgsUsage: loc.Get("<chat> <poll>"),
		Description: loc.Get(
			"Yours, or anyone's for an admin of the channel or of the workspace. It can't be opened again.",
		),
	}, 2, 2, true, func(ctx context.Context, _ *cli.Command, o *opened, m *api.ChatsMessageOutput) error {
		if err := st.Confirm(ctx, loc.Get("Close the poll %d of %s for good?", m.Seq, o.label)); err != nil {
			return err
		}
		if err := o.calls.ClosePoll(ctx, o.chat.Id, m.Id); err != nil {
			return err
		}
		return st.Printer.Message(nil, loc.Get("poll %d closed", m.Seq))
	})
}

// pick asks for the options of m to vote for.
func (o *opened) pick(ctx context.Context, env tui.Env, m *api.ChatsMessageOutput) ([]int64, error) {
	var mine []int64
	if m.Poll.MyVotes != nil {
		mine = *m.Poll.MyVotes
	}
	options := make([]tui.Option[int64], len(m.Poll.Options))
	for i, option := range m.Poll.Options {
		options[i] = tui.Option[int64]{Label: option.Text, Value: int64(i)}
		if !m.Poll.Multiple && slices.Contains(mine, int64(i)) {
			options[i].Label += " ✓"
		}
	}
	title := ""
	if m.Body != nil {
		// Without their names, people show as their ids.
		names, _ := o.r.MemberNames(ctx, nil, refs.MentionedIDs(*m.Body)...)
		title = refs.MessageLine(refs.MentionNames(*m.Body, names), titleRunes)
	}
	if m.Poll.Multiple {
		return tui.PickMany(ctx, env, title, options, mine) //nolint:wrapcheck // An aborted form, as is.
	}
	choice, err := tui.Pick(ctx, env, title, options)
	return []int64{choice}, err //nolint:wrapcheck // An aborted form, as is.
}

// titleRunes is how much of a question its picker shows.
const titleRunes = 100

// completeOptions completes the options of the poll a command line names:
// their numbers, described by their text.
func completeOptions(st *app.State) complete.Func {
	return func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		if cmd.Args().Len() < 2 {
			return nil, nil
		}
		o, err := open(ctx, st, cmd.Args().First())
		if err != nil {
			return nil, err
		}
		m, err := o.poll(ctx, cmd.Args().Get(1), true)
		if err != nil {
			return nil, err
		}
		values := make([]complete.Value, len(m.Poll.Options))
		for i, option := range m.Poll.Options {
			values[i] = complete.Value{Value: strconv.Itoa(i + 1), Description: option.Text}
		}
		return values, nil
	}
}
