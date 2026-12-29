package messages

import (
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/realtime"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/live"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
)

// eventsPage is how many changes of a chat are read at once.
const eventsPage = 200

// The changes of a chat a follower shows, with refs.EventMessageCreated.
const (
	eventUpdated = "message.updated"
	eventDeleted = "message.deleted"
	eventReacted = "reaction.added"
	eventTaken   = "reaction.removed"
)

// change is what a follower shows of a change of the chat: a message, or a
// reaction to one.
type change struct {
	message  *api.ChatsMessageOutput
	reaction *reaction
}

// reaction is a reaction added to a message, or taken back.
type reaction struct {
	message, user uuid.UUID
	emoji         string
	taken         bool
}

// follower prints the messages of a chat, or of its thread shown, as they
// come.
type follower struct {
	o *opened
	// last is the last change of the chat read.
	last int64
	rows *output.ListWriter
}

// follow prints list, then the messages that come after it, until ctx ends.
func (o *opened) follow(ctx context.Context, list []api.ChatsMessageOutput) error {
	f := &follower{o: o, last: o.chat.LastSeq, rows: o.rows()}
	for i := range list {
		f.last = max(f.last, list[i].Seq)
	}
	if err := f.print(ctx, messageChanges(list)); err != nil {
		return err
	}
	w := live.Watcher{
		APIURL: o.ws.APIURL, Client: o.r.Client(), HTTP: o.st.HTTP,
		Match: func(fr realtime.Frame) bool {
			return fr.Type == realtime.FrameChatEvent && fr.Chat == o.chat.Id.String()
		},
		Read: f.read,
	}
	if o.chat.Membership == nil {
		w.Workspace, w.Chat = o.r.Workspace(), o.chat.Id
	}
	return w.Run(ctx)
}

// read prints what the changes since the last one read say.
func (f *follower) read(ctx context.Context) error {
	for {
		events, more, err := f.o.r.ChatEvents(ctx, f.o.chat.Id, f.last, eventsPage)
		if refs.IsGone(err) {
			return f.reload(ctx)
		}
		if err != nil {
			return err
		}
		if err = f.printEvents(ctx, events); err != nil {
			return err
		}
		if len(events) > 0 {
			f.last = events[len(events)-1].Seq
		}
		if !more || len(events) == 0 {
			return nil
		}
	}
}

// printEvents prints what events say, the encryption of a private chat
// brought up to date first when they change it.
func (f *follower) printEvents(ctx context.Context, events []api.ChatsEventOutput) error {
	if private.Is(f.o.chat) && slices.ContainsFunc(events, regroups) {
		if err := f.regroup(ctx); err != nil {
			return err
		}
	}
	var changes []change
	for _, e := range events {
		if c, shown := f.shown(ctx, e); shown {
			changes = append(changes, c)
		}
	}
	f.know(ctx, changes)
	return f.print(ctx, changes)
}

// reload prints the messages after the last change read, when the server no
// longer has the changes since: what changed in older ones is not told.
func (f *follower) reload(ctx context.Context) error {
	c, err := f.o.r.Chat(ctx, f.o.chat.Id.String())
	if err != nil {
		return err
	}
	list, err := f.o.list(ctx, paging.Options{All: true}, f.o.chat.CreatedAt)
	if err != nil {
		return err
	}
	last := f.last
	for len(list) > 0 && list[0].Seq <= last {
		list = list[1:]
	}
	f.last = c.LastSeq
	for i := range list {
		f.last = max(f.last, list[i].Seq)
	}
	f.o.know(ctx, list)
	return f.print(ctx, messageChanges(list))
}

// shown is what to print of an event: a message posted, edited or deleted,
// or a reaction, in what is followed.
func (f *follower) shown(ctx context.Context, e api.ChatsEventOutput) (change, bool) {
	switch e.Type {
	case eventReacted, eventTaken:
		r, root := reactionOf(e)
		return change{reaction: r}, r != nil && f.follows(r.message, root)
	case refs.EventMessageCreated, eventUpdated, eventDeleted:
	default:
		return change{}, false
	}
	m, err := refs.AsMessage(e.Data)
	if err != nil {
		return change{}, false
	}
	if e.Type == eventUpdated && m.EditedAt == nil && !conversation.Used(m) {
		return change{}, false // A call going on, not a text changed nor a button used.
	}
	list := []api.ChatsMessageOutput{*m}
	f.o.r.Private().Open(ctx, f.o.chat.Id, list)
	m = &list[0]
	if r := private.ReactionOf(m); r != nil {
		return change{reaction: &reaction{
			message: r.Message, user: deref(m.Author), emoji: r.Emoji, taken: !r.On,
		}}, f.follows(r.Message, deref(m.ThreadRoot))
	}
	return change{message: m}, f.follows(m.Id, deref(m.ThreadRoot))
}

// regroups tells whether e changes who is in a chat, or their devices: the
// messages of a private chat are encrypted for these.
func regroups(e api.ChatsEventOutput) bool {
	if e.Type == refs.EventMessageCreated {
		return deref(e.Data)["kind"] == string(api.ChatsMessageOutputKindSystem)
	}
	return strings.HasPrefix(e.Type, "member.") || strings.HasPrefix(e.Type, "mls.")
}

// regroup brings the encryption of the chat up to date. What it can't do
// now waits for the next change.
func (f *follower) regroup(ctx context.Context) error {
	c, err := f.o.r.Chat(ctx, f.o.chat.Id.String())
	if err != nil {
		return err
	}
	_ = f.o.r.Private().Follow(ctx, c)
	return nil
}

// follows tells whether the message id, in the thread of root when it isn't
// zero, is in what is followed.
func (f *follower) follows(id, root uuid.UUID) bool {
	return f.o.text.Thread == uuid.Nil || id == f.o.text.Thread || root == f.o.text.Thread
}

// know reads the names of the people changes show.
func (f *follower) know(ctx context.Context, changes []change) {
	var messages []api.ChatsMessageOutput
	var people []uuid.UUID
	for _, c := range changes {
		if c.message != nil {
			messages = append(messages, *c.message)
		} else {
			people = append(people, c.reaction.user)
		}
	}
	f.o.know(ctx, messages, people...)
}

// print prints changes; the reactions for reading only: the lists have a
// message a row.
func (f *follower) print(ctx context.Context, changes []change) error {
	if f.o.reading() {
		if len(changes) == 0 {
			return nil
		}
		texts := make([]string, len(changes))
		for i, c := range changes {
			if c.message != nil {
				texts[i] = f.o.text.Markdown([]api.ChatsMessageOutput{*c.message}, nil)
			} else {
				texts[i] = "*" + f.o.reacted(c.reaction) + "*\n"
			}
		}
		return f.o.st.Printer.Append(ctx, strings.Join(texts, "\n"), pictures(), f.o.r.Picture)
	}
	for _, c := range changes {
		if c.message == nil {
			continue
		}
		if err := f.o.add(f.rows, c.message); err != nil {
			return err
		}
	}
	return nil
}

// reacted says who reacted to what, or took it back.
func (o *opened) reacted(r *reaction) string {
	loc := o.st.Locale
	who := conversation.Escape(o.text.Person(r.user))
	n, shown := o.text.Numbers[r.message]
	switch {
	case r.taken && shown:
		return loc.Get("%s took back %s from %d", who, r.emoji, n)
	case r.taken:
		return loc.Get("%s took back %s from an earlier message", who, r.emoji)
	case shown:
		return loc.Get("%s reacted with %s to %d", who, r.emoji, n)
	default:
		return loc.Get("%s reacted with %s to an earlier message", who, r.emoji)
	}
}

// messageChanges are the messages of list, as changes to print.
func messageChanges(list []api.ChatsMessageOutput) []change {
	changes := make([]change, len(list))
	for i := range list {
		changes[i].message = &list[i]
	}
	return changes
}

// reactionOf is the reaction e tells, nil when it can't be read, and the
// first message of the thread it is in, if any.
func reactionOf(e api.ChatsEventOutput) (*reaction, uuid.UUID) {
	data := deref(e.Data)
	idOf := func(key string) uuid.UUID {
		text, _ := data[key].(string)
		id, _ := uuid.Parse(text)
		return id
	}
	r := &reaction{message: idOf("message"), user: idOf("user"), taken: e.Type == eventTaken}
	r.emoji, _ = data["emoji"].(string)
	if r.message == uuid.Nil || r.emoji == "" {
		return nil, uuid.Nil
	}
	return r, idOf("thread_root")
}
