package conversation

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/private"
)

// The bounds of a poll, which are the server's.
const (
	minOptions  = 2
	maxOptions  = 20
	optionRunes = 200
)

// Poll is a poll to post; its question is the text of the message.
type Poll struct {
	Options             []string
	Multiple, Anonymous bool
	// OpenOptions lets those who answer add options.
	OpenOptions bool
	ClosesAt    *time.Time
}

// Set makes in a poll.
func (p Poll) Set(in *api.ChatsPostMessageInput) {
	poll := made(&in.Poll)
	poll.Options = p.Options
	poll.Multiple, poll.Anonymous, poll.OpenOptions = &p.Multiple, &p.Anonymous, &p.OpenOptions
	poll.ClosesAt = p.ClosesAt
}

// PollOptions are the options of a new poll, values holding one a line. The
// error says what the server would refuse.
func PollOptions(loc i18n.Locale, values []string) ([]string, error) {
	var options []string
	for _, value := range values {
		for line := range strings.Lines(value) {
			option := strings.TrimSpace(line)
			switch {
			case option == "":
				continue
			case utf8.RuneCountInString(option) > optionRunes:
				return nil, app.UsageError{Err: loc.Errorf(
					"an option takes %d characters at most: %s", optionRunes, option,
				)}
			case slices.Contains(options, option):
				return nil, app.UsageError{Err: loc.Errorf("the option %s is there twice", option)}
			}
			options = append(options, option)
		}
	}
	if len(options) < minOptions || len(options) > maxOptions {
		return nil, app.UsageError{Err: loc.Errorf("a poll takes %d to %d options", minOptions, maxOptions)}
	}
	return options, nil
}

// Choices are the options of the poll m that named names, by their text or
// their number from 1, as the server counts them: from 0.
func Choices(loc i18n.Locale, m *api.ChatsMessageOutput, named []string) ([]int64, error) {
	var choices []int64
	for _, name := range named {
		name = strings.TrimSpace(name)
		at := -1
		for i, option := range m.Poll.Options {
			if strings.EqualFold(option.Text, name) {
				at = i
				break
			}
		}
		if n, err := strconv.Atoi(name); at < 0 && err == nil && n >= 1 && n <= len(m.Poll.Options) {
			at = n - 1
		}
		if at < 0 {
			return nil, app.UsageError{Err: loc.Errorf(
				"no option %s in this poll: give the text or the number of one, from 1 to %d",
				name, len(m.Poll.Options),
			)}
		}
		if !slices.Contains(choices, int64(at)) {
			choices = append(choices, int64(at))
		}
	}
	if len(choices) > 1 && !m.Poll.Multiple {
		return nil, app.UsageError{Err: loc.Errorf("this poll takes one choice")}
	}
	return choices, nil
}

// Vote makes choices, options counted from 0, the user's votes on a poll,
// in place of the ones they had. None takes them back.
func (c Client) Vote(ctx context.Context, chat, message uuid.UUID, choices []int64) error {
	var err error
	if len(choices) == 0 {
		_, err = c.R.Client().ChatsIdMessagesMessageIdVotesDeleteWithResponse(ctx, chat, message,
			&api.ChatsIdMessagesMessageIdVotesDeleteParams{XBusypeopleWorkspace: c.R.Workspace()})
	} else {
		_, err = c.R.Client().ChatsIdMessagesMessageIdVotesPutWithResponse(ctx, chat, message,
			&api.ChatsIdMessagesMessageIdVotesPutParams{XBusypeopleWorkspace: c.R.Workspace()},
			api.ChatsPutVotesInput{Options: choices})
	}
	if err != nil {
		return c.St.APIError(c.WS, err)
	}
	return nil
}

// AddOption adds an option at the end of a poll whose author lets others
// do so. It doesn't vote for it.
func (c Client) AddOption(
	ctx context.Context,
	chat, message uuid.UUID,
	text string,
) (*api.ChatsPollOptionAddedOutput, error) {
	res, err := c.R.Client().ChatsIdMessagesMessageIdOptionsPostWithResponse(ctx, chat, message,
		&api.ChatsIdMessagesMessageIdOptionsPostParams{XBusypeopleWorkspace: c.R.Workspace()},
		api.ChatsPostPollOptionInput{Text: text})
	if err != nil {
		return nil, c.St.APIError(c.WS, err)
	}
	return res.JSON201, nil
}

// ClosePoll ends the votes on a poll.
func (c Client) ClosePoll(ctx context.Context, chat, message uuid.UUID) error {
	_, err := c.R.Client().ChatsIdMessagesMessageIdClosePostWithResponse(ctx, chat, message,
		&api.ChatsIdMessagesMessageIdClosePostParams{XBusypeopleWorkspace: c.R.Workspace()})
	if err != nil {
		return c.St.APIError(c.WS, err)
	}
	return nil
}

// TakesPolls refuses the private chats, label naming chat: the server, which
// counts the votes, can't read them.
func (c Client) TakesPolls(chat *api.ChatsChatOutput, label string) error {
	if private.Is(chat) {
		return c.St.Locale.Errorf("%s is end-to-end encrypted: private chats have no polls", label)
	}
	return nil
}

// poll are the lines of a poll: its options numbered, those the user chose
// marked, then how it works.
func (t *Text) poll(m *api.ChatsMessageOutput) string {
	loc, p := t.Locale, m.Poll
	mine := deref(p.MyVotes)
	var b strings.Builder
	for i, option := range p.Options {
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(". ")
		b.WriteString(loc.GetN("%s: %d vote", "%s: %d votes", int(option.Votes), Escape(option.Text), option.Votes))
		if slices.Contains(mine, int64(i)) {
			b.WriteString(" ✓")
		}
		if voters := deref(option.Voters); t.Voters && len(voters) > 0 {
			b.WriteString(" (")
			b.WriteString(Escape(t.people(voters)))
			b.WriteString(")")
		}
		b.WriteString("\n")
	}
	var how []string
	if p.Multiple {
		how = append(how, loc.Get("several choices"))
	}
	if p.Anonymous {
		how = append(how, loc.Get("anonymous"))
	}
	switch {
	case p.Closed:
		how = append(how, loc.Get("closed"))
	case p.ClosesAt != nil:
		how = append(how, loc.Get("closes %s", Moment(t.Locale, *p.ClosesAt)))
	}
	if p.OpenOptions && !p.Closed {
		how = append(how, loc.Get("anyone can add an option"))
	}
	if len(how) > 0 {
		b.WriteString("\n*")
		b.WriteString(strings.Join(how, " · "))
		b.WriteString("*")
	}
	return strings.TrimRight(b.String(), "\n")
}

// made points p to a new value, whose type may have no name.
func made[T any](p **T) *T {
	*p = new(T)
	return *p
}
