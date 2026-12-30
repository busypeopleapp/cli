package chats

import (
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"github.com/google/uuid"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
)

// shownMembers is how many members bp chats show names.
const shownMembers = 20

// shown is a chat with its first members and its pinned messages.
type shown struct {
	api.ChatsChatOutput

	Label  string               `json:"label"`
	People []member             `json:"people"`
	Pins   []api.ChatsPinOutput `json:"pins"`
	names  map[uuid.UUID]string `json:"-"`
	link   refs.Link            `json:"-"`
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "show",
		Usage:     loc.Get("Show a chat: its details, members and pinned messages"),
		ArgsUsage: loc.Get("<chat>"),
		Flags:     []cli.Flag{refs.WebFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			o, c, err := openChat(ctx, st, cmd)
			if err != nil {
				return err
			}
			if cmd.Bool(refs.FlagWeb) {
				return refs.Browse(st, o.r.ChatLink(c.Id), false)
			}
			s, err := o.details(ctx, c)
			if err != nil {
				return err
			}
			return st.Printer.Object(s, fields(st, s))
		},
	}, complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}})
}

// details reads the first members and the pins of c.
func (o *opened) details(ctx context.Context, c *api.ChatsChatOutput) (*shown, error) {
	people, err := o.members(ctx, c.Id, paging.Options{Limit: shownMembers})
	if err != nil {
		return nil, err
	}
	pins, err := o.r.Pins(ctx, c.Id)
	if err != nil {
		return nil, err
	}
	s := &shown{
		ChatsChatOutput: *c, Label: o.name(ctx, c), People: people, Pins: pins, link: o.r.ChatLink(c.Id),
	}
	var authors []uuid.UUID
	for _, p := range s.Pins {
		if p.Message.Author != nil {
			authors = append(authors, *p.Message.Author)
		}
	}
	s.names, _ = o.r.MemberNames(ctx, nil, authors...)
	return s, nil
}

// fields are the details of s.
func fields(st *app.State, s *shown) []output.Field {
	loc := st.Locale
	list := []output.Field{
		{Label: loc.Get("ID"), Value: s.Id.String()},
		{Label: loc.Get("Name"), Value: s.Label},
		{Label: loc.Get("Kind"), Value: string(s.Kind)},
		{Label: loc.Get("Visibility"), Value: string(s.Visibility)},
	}
	if s.State != api.ChatsChatOutputStateOpen {
		list = append(list, output.Field{Label: loc.Get("State"), Value: string(s.State)})
	}
	if d := deref(s.Description); d != "" {
		list = append(list, output.Field{Label: loc.Get("Description"), Value: d})
	}
	if s.Kind == api.ChatsChatOutputKindChannel {
		list = append(list, output.Field{Label: loc.Get("Members invite"), Value: yesNo(st, s.MembersCanInvite)})
	}
	list = append(list,
		output.Field{Label: loc.Get("Messages"), Value: count(s.MessagesCount)},
		output.Field{Label: loc.Get("Last message"), Value: moment(loc, s.LastMessageAt)},
	)
	if m := s.Membership; m != nil {
		list = append(
			list,
			output.Field{Label: loc.Get("My role"), Value: string(m.Role)},
			output.Field{
				Label: loc.Get("Notifications"),
				Value: notifications(st, string(m.Notify), m.Muted, m.MutedUntil),
			},
		)
		if m.Hidden {
			list = append(list, output.Field{Label: loc.Get("Hidden"), Value: loc.Get("yes")})
		}
	} else {
		list = append(list, output.Field{Label: loc.Get("My role"), Value: loc.Get("not a member")})
	}
	list = append(list, output.Field{Label: loc.Get("Members"), Value: peopleText(st, s)})
	if len(s.Pins) > 0 {
		list = append(list, output.Field{Label: loc.Get("Pinned"), Value: pinsText(st, s)})
	}
	return append(list, output.Field{Label: loc.Get("Link"), Value: s.link.URL})
}

// peopleText names the members of s, one a line, admins said so.
func peopleText(st *app.State, s *shown) string {
	loc := st.Locale
	lines := make([]string, 0, len(s.People)+1)
	for _, m := range s.People {
		line := m.Name
		if m.Role == api.ChatsMemberOutputRoleAdmin {
			line = loc.Get("%s (admin)", m.Name)
		}
		lines = append(lines, line)
	}
	if more := int(s.MembersCount) - len(s.People); more > 0 {
		lines = append(lines, loc.GetN("… and %d more", "… and %d more", more, more))
	}
	return strings.Join(lines, "\n")
}

// pinsText is the start of the pinned messages of s, one a line, after who
// wrote them.
func pinsText(st *app.State, s *shown) string {
	lines := make([]string, len(s.Pins))
	for i, p := range s.Pins {
		text := strings.Join(strings.Fields(deref(p.Message.Body)), " ")
		if m, err := refs.AsMessage(p.Message); err == nil && private.Encrypted(m) {
			text = private.Label(st.Locale, m)
		}
		if text == "" {
			text = string(p.Message.Kind)
		}
		const most = 80
		if runes := []rune(text); len(runes) > most {
			text = string(slices.Concat(runes[:most], []rune("…")))
		}
		if p.Message.Author != nil {
			text = personName(s.names, *p.Message.Author) + ": " + text
		}
		lines[i] = text
	}
	return strings.Join(lines, "\n")
}
