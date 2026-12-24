package chatview

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/tui"
)

// ballot is a vote being given on the poll selected.
type ballot struct {
	message uuid.UUID
	// digits is the number being typed, for polls of more than 9 options.
	digits string
	// chosen are the options chosen so far, from 0.
	chosen []int64
}

// vote starts a vote on m, with what the user chose already.
func (v *View) vote(m *api.ChatsMessageOutput) {
	loc := v.env.Locale
	switch {
	case m.Poll == nil:
		v.say("", loc.Errorf("only a poll takes votes"))
	case m.Poll.Closed:
		v.say("", loc.Errorf("this poll is closed"))
	default:
		v.ballot = &ballot{message: m.Id, chosen: slices.Clone(deref(m.Poll.MyVotes))}
	}
}

// ballotKey is a key of a vote: the number of an option chooses it, or not
// any more. The vote is sent at once when the poll takes one choice, with
// Enter otherwise.
func (v *View) ballotKey(msg tea.KeyPressMsg) tea.Cmd {
	b, m := v.ballot, v.selected()
	if m == nil || m.Id != b.message || m.Poll == nil || key.Matches(msg, v.keys.Back) {
		v.ballot = nil
		return nil
	}
	most := len(m.Poll.Options)
	switch text := msg.String(); {
	case key.Matches(msg, v.keys.Enter):
		if b.digits != "" {
			return v.choose(m)
		}
		return v.cast(m)
	case text == "backspace":
		b.digits = b.digits[:max(len(b.digits)-1, 0)]
	case len(text) == 1 && text[0] >= '0' && text[0] <= '9':
		n, _ := strconv.Atoi(b.digits + text) // Digits, always a number.
		if n < 1 || n > most {
			return nil
		}
		b.digits += text
		if n*10 > most {
			return v.choose(m) // No longer number is one.
		}
	}
	return nil
}

// choose chooses the option typed, or leaves it when it was chosen.
func (v *View) choose(m *api.ChatsMessageOutput) tea.Cmd {
	b := v.ballot
	n, _ := strconv.Atoi(b.digits)
	b.digits = ""
	choice := int64(n - 1)
	was := slices.Contains(b.chosen, choice)
	if !m.Poll.Multiple {
		b.chosen = nil
	}
	if was {
		b.chosen = slices.DeleteFunc(b.chosen, func(c int64) bool { return c == choice })
	} else {
		b.chosen = append(b.chosen, choice)
	}
	if m.Poll.Multiple {
		return nil
	}
	return v.cast(m)
}

// cast sends the vote.
func (v *View) cast(m *api.ChatsMessageOutput) tea.Cmd {
	loc, chat, id, seq, chosen := v.env.Locale, v.room.chat.Id, m.Id, m.Seq, v.ballot.chosen
	v.ballot = nil
	if len(chosen) == 0 && len(deref(m.Poll.MyVotes)) == 0 {
		return nil
	}
	return v.act(func(ctx context.Context) (string, error) {
		done := loc.Get("voted on the poll %d", seq)
		if len(chosen) == 0 {
			done = loc.Get("votes taken back from the poll %d", seq)
		}
		return done, v.calls.Vote(ctx, chat, id, chosen)
	})
}

// balloting is the line over the text during a vote.
func (v *View) balloting() string {
	loc, theme := v.env.Locale, v.env.Theme
	numbers := make([]string, 0, len(v.ballot.chosen)+1)
	for _, choice := range slices.Sorted(slices.Values(v.ballot.chosen)) {
		numbers = append(numbers, strconv.FormatInt(choice+1, 10))
	}
	if v.ballot.digits != "" {
		numbers = append(numbers, v.ballot.digits+"_")
	}
	help := loc.Get("the number of an option votes for it, the same again takes it back")
	if m := v.selected(); m != nil && m.Poll != nil && m.Poll.Multiple {
		help = loc.Get("the numbers of the options, then enter votes")
	}
	return " " + theme.Heading().Render(loc.Get("Vote:")) + " " + strings.Join(numbers, " ") +
		"  " + theme.Faint().Render(help)
}

// newPoll asks for a poll, the text written its question, then posts it.
func (v *View) newPoll() tea.Cmd {
	if v.sending || v.room == nil {
		return nil
	}
	if err := v.calls.TakesPolls(&v.room.chat, v.room.label); err != nil {
		v.say("", err)
		return nil
	}
	loc := v.env.Locale
	if v.draft.edit != nil {
		v.say("", loc.Errorf("a poll is a new message: Esc leaves the one being changed"))
		return nil
	}
	v.sending = true
	written, at := v.composer.Value(), v.here()
	var sent sentMsg
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, env tui.Env) error {
		question, options, several := oneLine(written), "", ""
		err := tui.Form(ctx, env, []tui.FormField{
			{Title: loc.Get("Question"), Value: &question, Required: true},
			{
				Title:    loc.Get("Options, one a line"),
				Value:    &options,
				Required: true,
				Lines:    true,
				Check: func(s string) error {
					_, errOptions := conversation.PollOptions(loc, []string{s})
					return errOptions //nolint:wrapcheck // Shown under the field.
				},
			},
			{Title: loc.Get("Several choices"), Value: &several, Options: []tui.Option[string]{
				{Label: loc.Get("No")}, {Label: loc.Get("Yes"), Value: "true"},
			}},
		})
		if err != nil {
			return err //nolint:wrapcheck // An aborted form, as is.
		}
		poll := &conversation.Poll{Multiple: several != ""}
		if poll.Options, err = conversation.PollOptions(loc, []string{options}); err != nil {
			return err
		}
		sent, _ = v.post(question, nil, poll)().(sentMsg)
		return sent.err
	}, func(err error) tea.Msg {
		sent.err = err
		sent.place, sent.text = at, written
		return sent
	})
}
