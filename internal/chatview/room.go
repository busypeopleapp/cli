package chatview

import (
	"context"
	"errors"
	"maps"
	"slices"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/tui"
)

// roomPage is how many messages are read at first, then each time the user
// scrolls past the oldest.
const roomPage = 50

// room is what is open: a chat, or one of its threads.
type room struct {
	chat  api.ChatsChatOutput
	label string
	// root is the first message of the thread, zero for the chat itself.
	root uuid.UUID
	// back is the chat the thread was opened from.
	back *room

	// list are the messages shown, and raw those read: in a private chat,
	// reactions are messages too, folded into the ones they are about.
	list, raw []api.ChatsMessageOutput
	loaded    bool
	// locked is why this machine can't take part in a private chat.
	locked string
	// older is that the server has messages before the first.
	older    bool
	selected uuid.UUID
	// seen is the last change read when the room opened: what others posted
	// since is new. marked is the last one marked read.
	seen, marked int64
	reading      bool
	again        bool
}

// fold makes the messages shown from those read.
func (r *room) fold() {
	raw := r.raw
	if r.back != nil {
		// The reactions to the first message of the thread made in the chat.
		var made []api.ChatsMessageOutput
		for i := range r.back.raw {
			if o := private.ReactionOf(&r.back.raw[i]); o != nil && o.Message == r.root {
				made = append(made, r.back.raw[i])
			}
		}
		raw = append(made, raw...)
	}
	r.list = private.Fold(raw)
}

// roomMsg is the messages of a room, read: all those shown, or the ones
// before them.
type roomMsg struct {
	room   *room
	list   []api.ChatsMessageOutput
	before bool
	older  bool
	names  map[uuid.UUID]string
	// admin is that the user is one, when the messages have buttons for
	// admins.
	admin bool
	// locked is why this machine can't take part in a private chat.
	locked string
	err    error
}

// enter opens a chat, on its latest messages.
func (v *View) enter(e entry) tea.Cmd {
	v.chat = e.chat.Id
	if v.room != nil && v.room.chat.Id == e.chat.Id && v.room.root == uuid.Nil {
		return nil
	}
	seen := e.unread.LastReadSeq
	if e.unread.Chat == uuid.Nil && e.chat.Membership != nil {
		seen = e.chat.Membership.LastReadSeq
	}
	if e.chat.Membership == nil {
		seen = e.chat.LastSeq // Not a member: nothing is new.
	}
	v.show(&room{chat: e.chat, label: e.label, seen: seen, marked: seen})
	return v.load()
}

// show puts a room on the screen, with the text left there.
func (v *View) show(r *room) {
	v.keep()
	v.room = r
	v.text.Thread = r.root
	v.follow = r.selected == uuid.Nil
	v.offset = 0
	v.page = page{}
	v.restore()
}

// thread opens the thread of a message; a reply is in its own already.
func (v *View) thread(m *api.ChatsMessageOutput) tea.Cmd {
	if v.room.root != uuid.Nil || m.Kind == api.ChatsMessageOutputKindSystem {
		return nil
	}
	v.show(&room{
		chat: v.room.chat, label: v.room.label, root: m.Id, back: v.room,
		list: []api.ChatsMessageOutput{*m}, seen: v.room.chat.LastSeq,
	})
	return tea.Batch(v.load(), v.turn(onText))
}

// leave goes back from a thread to its chat.
func (v *View) leave() tea.Cmd {
	v.show(v.room.back)
	return v.load()
}

// load reads the messages of the room again, the latest when it has none;
// after the read going on if there is one.
func (v *View) load() tea.Cmd {
	r := v.room
	if r == nil {
		return nil
	}
	if r.reading {
		r.again = true
		return nil
	}
	r.reading = true
	c, root, loaded, older, known := r.chat, r.root, r.loaded, r.older, maps.Clone(v.text.Names)
	chat, first := c.Id, int64(0)
	if len(r.raw) > 0 {
		first = r.raw[0].Seq
	}
	return func() tea.Msg {
		msg := roomMsg{room: r, older: older}
		if private.Is(&c) {
			if !loaded {
				// What fails here is met again, and told, by what needs it.
				_ = v.calls.R.Private().Follow(v.ctx, &c)
			}
			if err := v.calls.R.Private().Ready(v.ctx); err != nil {
				msg.locked = err.Error()
			}
		}
		switch {
		case root != uuid.Nil:
			msg.list, msg.err = v.calls.R.Thread(v.ctx, chat, root)
		case loaded && first > 0:
			msg.list, msg.err = v.calls.R.MessagesFrom(v.ctx, chat, first)
		default:
			msg.list, msg.err = v.calls.R.MessagesPage(v.ctx, chat,
				api.ChatsIdMessagesGetParams{Limit: new(int32(roomPage))})
			msg.older = len(msg.list) == roomPage
		}
		msg.names, msg.admin = v.people(v.ctx, known, msg.list), v.administer(v.ctx, msg.list)
		return msg
	}
}

// loadOlder reads the messages before those shown.
func (v *View) loadOlder() tea.Cmd {
	r := v.room
	if r == nil || !r.older || r.reading || len(r.raw) == 0 {
		return nil
	}
	r.reading = true
	chat, first, known := r.chat.Id, r.raw[0].Seq, maps.Clone(v.text.Names)
	return func() tea.Msg {
		list, err := v.calls.R.MessagesPage(v.ctx, chat,
			api.ChatsIdMessagesGetParams{Before: &first, Limit: new(int32(roomPage))})
		return roomMsg{
			room: r, list: list, locked: r.locked, before: true, older: len(list) == roomPage,
			names: v.people(v.ctx, known, list), admin: v.administer(v.ctx, list), err: err,
		}
	}
}

func (v *View) gotRoom(msg roomMsg) tea.Cmd {
	r := msg.room
	r.reading = false
	v.know(msg.names)
	v.text.Admin = v.text.Admin || msg.admin
	switch {
	case msg.err != nil:
		if r == v.room {
			v.say("", msg.err)
		}
	case msg.before:
		r.raw, r.older = append(msg.list, r.raw...), msg.older
		r.fold()
	default:
		if msg.locked != "" && msg.locked != r.locked && r == v.room {
			v.say("", errors.New(msg.locked)) //nolint:err113 // Explained already.
		}
		r.raw, r.older, r.loaded, r.locked = msg.list, msg.older, true, msg.locked
		r.fold()
	}
	if r.again {
		r.again = false
		if r == v.room {
			return v.load()
		}
	}
	return nil
}

// markRead marks read what is on the screen: the latest messages, when the
// terminal has the focus.
func (v *View) markRead() tea.Cmd {
	r := v.room
	if r == nil || !r.loaded || v.away || !v.follow || r.chat.Membership == nil || len(r.raw) == 0 {
		return nil
	}
	last := r.raw[len(r.raw)-1].Seq
	if last <= r.marked || (r.root != uuid.Nil && len(r.raw) == 1) {
		return nil
	}
	r.marked = last
	return func() tea.Msg {
		// A thread the user doesn't follow has nothing to mark, and what
		// isn't marked now is with the next message.
		if _, err := v.calls.MarkRead(v.ctx, r.chat.Id, r.root, last); err != nil {
			return nil
		}
		return readMsg{}
	}
}

// readMsg says that a chat was marked read: the list counts again.
type readMsg struct{}

// selected is the message selected, nil when none is.
func (v *View) selected() *api.ChatsMessageOutput {
	if v.room == nil {
		return nil
	}
	if i := indexOf(v.room.list, v.room.selected); i >= 0 {
		return &v.room.list[i]
	}
	return nil
}

// turnToMessages selects the latest message when none is.
func (v *View) turnToMessages() tea.Cmd {
	if v.room == nil || len(v.room.list) == 0 {
		return nil
	}
	if v.selected() == nil {
		v.room.selected = v.room.list[len(v.room.list)-1].Id
		v.reveal()
	}
	return v.turn(onMessages)
}

// selectBy selects the message rows after the one selected.
func (v *View) selectBy(rows int) tea.Cmd {
	list := v.room.list
	if len(list) == 0 {
		return nil
	}
	i := indexOf(list, v.room.selected)
	if i < 0 {
		i = len(list) - 1
	}
	to := min(max(i+rows, 0), len(list)-1)
	v.room.selected = list[to].Id
	v.reveal()
	if to == 0 {
		return v.loadOlder()
	}
	return nil
}

func (v *View) messagesKey(msg tea.KeyPressMsg) tea.Cmd {
	k := v.keys
	switch {
	case key.Matches(msg, k.Quit):
		return tea.Quit
	case key.Matches(msg, k.Write):
		return v.turn(onText)
	case key.Matches(msg, k.Prev):
		return v.turn(onChats)
	case key.Matches(msg, k.Back):
		if v.room != nil && v.room.root != uuid.Nil {
			return v.leave()
		}
		return v.turn(onChats)
	}
	if v.room == nil {
		return nil
	}
	switch {
	case key.Matches(msg, k.Up):
		return v.selectBy(-1)
	case key.Matches(msg, k.Down):
		return v.selectBy(1)
	case key.Matches(msg, k.Top):
		return v.selectBy(-len(v.room.list))
	case key.Matches(msg, k.Bottom):
		return v.selectBy(len(v.room.list))
	case key.Matches(msg, k.Browse):
		return v.browse(v.room.chat.Id)
	}
	if m := v.selected(); m != nil {
		return v.messageKey(msg, m)
	}
	return nil
}

// messageKey does what a key asks of the message selected.
func (v *View) messageKey(msg tea.KeyPressMsg, m *api.ChatsMessageOutput) tea.Cmd {
	loc, k := v.env.Locale, v.keys
	if m.DeletedAt != nil {
		return nil
	}
	chat, id, seq := v.room.chat.Id, m.Id, m.Seq
	switch {
	case key.Matches(msg, k.Thread):
		return v.thread(m)
	case key.Matches(msg, k.Copy):
		body := v.text.Mentions(deref(m.Body))
		return tui.Copy(v.env, func() (string, error) { return body, nil })
	case m.Kind == api.ChatsMessageOutputKindSystem:
	case v.onlySends() && (key.Matches(msg, k.Reply) || key.Matches(msg, k.Edit)):
		v.say("", loc.Errorf("this bot only sends messages: you can't write to it"))
	case key.Matches(msg, k.Reply):
		kept := *m // The list is replaced by each read.
		if v.draft.edit != nil {
			v.write("")
		}
		v.draft.reply, v.draft.edit = &kept, nil
		return v.turn(onText)
	case key.Matches(msg, k.React):
		v.reacting = true
		v.emoji.Reset()
		return v.emoji.Focus()
	case key.Matches(msg, k.Vote):
		v.vote(m)
	case key.Matches(msg, k.Act):
		v.press(m)
	case key.Matches(msg, k.Edit):
		if deref(m.Author) != v.me || m.Ciphertext != nil {
			v.say("", loc.Errorf("only a message of yours can be changed"))
			return nil
		}
		return v.startEdit(m)
	case key.Matches(msg, k.Delete):
		v.ask = &question{
			text: loc.Get("Delete the message %d? y/n", seq),
			do: func() tea.Cmd {
				return v.act(func(ctx context.Context) (string, error) {
					return loc.Get("message %d deleted", seq), v.calls.Delete(ctx, chat, id)
				})
			},
		}
	case key.Matches(msg, k.Pin):
		pinned := deref(m.Pinned)
		return v.act(func(ctx context.Context) (string, error) {
			done := loc.Get("message %d pinned", seq)
			if pinned {
				done = loc.Get("message %d unpinned", seq)
			}
			return done, v.calls.Pin(ctx, chat, id, !pinned)
		})
	}
	return nil
}

// quick are the reactions given with one key, 1 to 6.
var quick = []string{"👍", "❤️", "😂", "🎉", "👀", "✅"}

func (v *View) emojiKey(msg tea.KeyPressMsg) tea.Cmd {
	emoji := ""
	switch text := msg.String(); {
	case key.Matches(msg, v.keys.Back):
		v.reacting = false
		return nil
	case key.Matches(msg, v.keys.Enter):
		emoji = oneLine(v.emoji.Value())
	case v.emoji.Value() == "" && len(text) == 1 && text[0] >= '1' && int(text[0]-'1') < len(quick):
		emoji = quick[text[0]-'1']
	default:
		return v.typed(msg)
	}
	v.reacting = false
	m := v.selected()
	if m == nil || emoji == "" {
		return nil
	}
	loc, chat, root, id, seq := v.env.Locale, v.room.chat, v.room.root, m.Id, m.Seq
	mine := v.reacted(m, emoji)
	return v.act(func(ctx context.Context) (string, error) {
		done := loc.Get("%s added to the message %d", emoji, seq)
		if mine {
			done = loc.Get("%s taken back from the message %d", emoji, seq)
		}
		return done, v.calls.React(ctx, &chat, id, root, emoji, !mine)
	})
}

// reacted tells whether the user reacted to m with emoji.
func (v *View) reacted(m *api.ChatsMessageOutput, emoji string) bool {
	for _, r := range deref(m.Reactions) {
		if r.Emoji == emoji {
			return slices.Contains(r.Users, v.me)
		}
	}
	return false
}

// place is where a text is written: a chat, or one of its threads.
type place struct{ chat, root uuid.UUID }

// line is m on one line, for the line over the text.
func (v *View) line(m *api.ChatsMessageOutput) string {
	const most = 60
	if author := v.text.Author(m); author != "" {
		return author + ": " + v.text.Line(m, most)
	}
	return v.text.Line(m, most)
}
