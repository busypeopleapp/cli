package chatview

import (
	"context"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
)

// entry is a chat of the list, with what the user has not read there.
type entry struct {
	chat   api.ChatsChatOutput
	label  string
	unread api.ChatsSyncEntryOutput
}

// chatsMsg is the list of chats, read.
type chatsMsg struct {
	chats []entry
	there map[uuid.UUID]api.RealtimePresenceOutputStatus
	err   error
}

// loadChats reads the chats, again after the read going on if there is one.
func (v *View) loadChats() tea.Cmd {
	if v.listing {
		v.listAgain = true
		return nil
	}
	v.listing = true
	return func() tea.Msg {
		chats, err := v.calls.R.Chats(v.ctx, api.ChatsGetParams{})
		if err != nil {
			return chatsMsg{err: err}
		}
		unread, err := v.calls.R.Unread(v.ctx)
		if err != nil {
			return chatsMsg{err: err}
		}
		names := v.calls.R.ChatNames(v.ctx, chats...)
		list := make([]entry, len(chats))
		for i, c := range chats {
			list[i] = entry{chat: c, label: names[c.Id], unread: unread[c.Id]}
		}
		return chatsMsg{chats: list, there: v.peers(chats)}
	}
}

func (v *View) gotChats(msg chatsMsg) tea.Cmd {
	v.listing = false
	var cmds []tea.Cmd
	if v.listAgain {
		v.listAgain = false
		cmds = append(cmds, v.loadChats())
	}
	if msg.err != nil {
		v.say("", msg.err)
		return tea.Batch(cmds...)
	}
	v.chats = msg.chats
	if msg.there != nil {
		v.there = msg.there
	}
	if v.room == nil && len(v.chats) > 0 {
		cmds = append(cmds, v.enter(v.chats[0]))
	}
	if v.room != nil {
		if i := v.find(v.room.chat.Id); i >= 0 {
			v.room.chat, v.room.label = v.chats[i].chat, v.chats[i].label
		}
	}
	return tea.Batch(append(cmds, v.regroup())...)
}

// regroupedMsg says that the encryption of the private chats is up to date.
type regroupedMsg struct{}

// regroup brings the encryption of the private chats that changed up to
// date: this machine is let in, and lets the devices of others in. One runs
// at a time; what fails waits for the next change.
func (v *View) regroup() tea.Cmd {
	if v.regrouping {
		return nil
	}
	v.regrouping = true
	chats, entries := make([]api.ChatsChatOutput, len(v.chats)), make([]api.ChatsSyncEntryOutput, len(v.chats))
	for i, e := range v.chats {
		chats[i], entries[i] = e.chat, e.unread
	}
	return func() tea.Msg {
		_ = v.calls.R.Private().FollowAll(v.ctx, chats, entries)
		return regroupedMsg{}
	}
}

func (v *View) find(id uuid.UUID) int {
	return slices.IndexFunc(v.chats, func(e entry) bool { return e.chat.Id == id })
}

// listed are the chats the filter keeps.
func (v *View) listed() []entry {
	words := strings.Fields(strings.ToLower(v.filter.Value()))
	if len(words) == 0 {
		return v.chats
	}
	var list []entry
	for _, e := range v.chats {
		label := strings.ToLower(e.label)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(label, w) }) {
			list = append(list, e)
		}
	}
	return list
}

// cursor is the row of the list the cursor is on, the first when its chat
// is not there.
func (v *View) cursor(list []entry) int {
	return max(slices.IndexFunc(list, func(e entry) bool { return e.chat.Id == v.chat }), 0)
}

// move moves the cursor of the list by rows.
func (v *View) move(rows int) {
	list := v.listed()
	if len(list) == 0 {
		return
	}
	v.chat = list[min(max(v.cursor(list)+rows, 0), len(list)-1)].chat.Id
}

func (v *View) chatsKey(msg tea.KeyPressMsg) tea.Cmd {
	k := v.keys
	switch {
	case key.Matches(msg, k.Quit):
		return tea.Quit
	case key.Matches(msg, k.Up):
		v.move(-1)
	case key.Matches(msg, k.Down):
		v.move(1)
	case key.Matches(msg, k.Top):
		v.move(-len(v.chats))
	case key.Matches(msg, k.Bottom):
		v.move(len(v.chats))
	case key.Matches(msg, k.Filter):
		v.filtering = true
		return v.filter.Focus()
	case key.Matches(msg, k.Open):
		return v.openListed()
	case key.Matches(msg, k.Browse):
		if list := v.listed(); len(list) > 0 {
			return v.browse(list[v.cursor(list)].chat.Id)
		}
	case key.Matches(msg, k.Back) && v.filter.Value() != "":
		v.filter.Reset()
	case key.Matches(msg, k.Write), key.Matches(msg, k.Back):
		return v.turn(onText)
	case key.Matches(msg, k.Prev):
		return v.turnToMessages()
	}
	return nil
}

func (v *View) filterKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, v.keys.Back):
		v.filter.Reset()
		v.filter.Blur()
		v.filtering = false
		return nil
	case key.Matches(msg, v.keys.Enter):
		v.filter.Blur()
		v.filtering = false
		return v.openListed()
	case msg.String() == "up":
		v.move(-1)
		return nil
	case msg.String() == "down":
		v.move(1)
		return nil
	}
	return v.typed(msg)
}

// openListed opens the chat the cursor is on, the whole list shown again.
func (v *View) openListed() tea.Cmd {
	list := v.listed()
	if len(list) == 0 {
		return nil
	}
	e := list[v.cursor(list)]
	v.filter.Reset()
	return tea.Batch(v.enter(e), v.turn(onText))
}

// neighbor opens the chat rows under the one open in the list.
func (v *View) neighbor(rows int) tea.Cmd {
	if v.room == nil || len(v.chats) == 0 {
		return nil
	}
	i := v.find(v.room.chat.Id) + rows
	if i < 0 || i >= len(v.chats) {
		return nil
	}
	return tea.Batch(v.enter(v.chats[i]), v.turn(onText))
}

// browse opens a chat in the browser.
func (v *View) browse(id uuid.UUID) tea.Cmd {
	return v.act(func(context.Context) (string, error) {
		link := v.calls.R.ChatLink(id).URL
		if v.calls.St.OpenURL == nil {
			return link, nil
		}
		return v.env.Locale.Get("Opened %s", link), v.calls.St.OpenURL(link)
	})
}

// label is the name of a chat out of the list, before it is read.
func (v *View) label(c *api.ChatsChatOutput) string {
	name := deref(c.Name)
	if c.Kind == api.ChatsChatOutputKindChannel {
		return "#" + name
	}
	return name
}
