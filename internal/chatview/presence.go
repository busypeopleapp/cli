package chatview

import (
	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/realtime"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
)

// moved is how many changes of presence may wait: the next reading of the
// chats gives those lost.
const moved = 64

// presenceMsg is a member who came, left, or changed their status.
type presenceMsg struct {
	user   uuid.UUID
	status api.RealtimePresenceOutputStatus
}

// peers reads the presence of the people of the direct chats, in a
// command; nil when it can't be read.
func (v *View) peers(chats []api.ChatsChatOutput) map[uuid.UUID]api.RealtimePresenceOutputStatus {
	var ids []uuid.UUID
	for i := range chats {
		if peer := chats[i].Peer; peer != nil {
			ids = append(ids, *peer)
		}
	}
	list, err := v.calls.R.Presence(v.ctx, ids...)
	if err != nil {
		return nil // Not worth an error: the chats are read.
	}
	there := make(map[uuid.UUID]api.RealtimePresenceOutputStatus, len(list))
	for id, p := range list {
		there[id] = p.Status
	}
	return there
}

// presence hands the view the presence f tells, if it does.
func (v *View) presence(f realtime.Frame) {
	// The socket tells it for each workspace shared with them.
	if f.Type != realtime.FramePresence || f.Workspace != v.calls.R.Workspace().String() {
		return
	}
	p, err := f.Presence()
	if err != nil {
		return
	}
	user, err := uuid.Parse(p.User)
	if err != nil {
		return
	}
	select {
	case v.moves <- presenceMsg{user: user, status: api.RealtimePresenceOutputStatus(p.Status)}:
	default:
	}
}

// moving waits for the next change of presence.
func (v *View) moving() tea.Cmd {
	return func() tea.Msg {
		select {
		case msg := <-v.moves:
			return msg
		case <-v.ctx.Done():
			return nil
		}
	}
}

func (v *View) gotPresence(msg presenceMsg) tea.Cmd {
	// Only the people of the direct chats show.
	if _, peer := v.there[msg.user]; peer {
		v.there[msg.user] = msg.status
	}
	return v.moving()
}

// dot marks the person of a direct chat in the list: ● online, ○ away,
// × do not disturb.
func (v *View) dot(peer *uuid.UUID) string {
	if peer == nil {
		return ""
	}
	theme := v.env.Theme
	switch v.there[*peer] {
	case realtime.StatusOnline:
		return " " + theme.Good().Render("●")
	case realtime.StatusAway:
		return " " + theme.Faint().Render("○")
	case realtime.StatusDND:
		return " " + theme.Bad().Render("×")
	case realtime.StatusOffline:
	}
	return ""
}

// presenceOf says the same in the header.
func (v *View) presenceOf(peer *uuid.UUID) string {
	if peer == nil {
		return ""
	}
	loc := v.env.Locale
	var text string
	switch v.there[*peer] {
	case realtime.StatusOnline:
		text = loc.Get("online")
	case realtime.StatusAway:
		text = loc.Get("away")
	case realtime.StatusDND:
		text = loc.Get("do not disturb")
	case realtime.StatusOffline:
		text = loc.Get("offline")
	default:
		return ""
	}
	return "  " + v.env.Theme.Faint().Render(text)
}
