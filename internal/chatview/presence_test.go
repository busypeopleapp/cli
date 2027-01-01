package chatview_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"busypeople.tech/server/pkg/realtime"
	tea "charm.land/bubbletea/v2"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
)

// direct is the line of the direct chat with Bob in the list.
func direct(screen string) string {
	for line := range strings.Lines(screen) {
		if at := strings.Index(line, "Bob Martin "); at >= 0 && at < 10 {
			return line
		}
	}
	return ""
}

// The person of a direct chat shows as there or not, in the list and in
// the header.
func TestPresence(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ status, dot, text string }{
		{"online", "Bob Martin ●", "online"},
		{"away", "Bob Martin ○", "away"},
		{"dnd", "Bob Martin ×", "do not disturb"},
		{"offline", "Bob Martin  ", "offline"},
	} {
		s := general()
		s.peer = c.status
		with(t, s, func(u *user) {
			assert.Contains(t, direct(u.screen()), c.dot)
			assert.NotContains(t, u.screen(), c.text, "general is no one's")
			u.alt(tea.KeyDown)
			u.alt(tea.KeyDown)
			assert.Contains(t, strings.SplitN(u.screen(), "\n", 2)[0], "Bob Martin  "+c.text)
		})
	}
}

// A change of presence shows as it comes, but that of another workspace.
func TestPresenceChanges(t *testing.T) {
	t.Parallel()
	shown := make(chan struct{})
	srv := httptest.NewServer(presences(t, shown))
	t.Cleanup(srv.Close)
	s := general()
	s.peer, s.socket = "online", srv.URL
	with(t, s, func(u *user) {
		l := &loop{user: u, msgs: make(chan tea.Msg), done: make(chan struct{})}
		defer close(l.done)
		l.start(u.v.Init())
		l.until("Bob Martin ●")
		close(shown)
		l.until("Bob Martin ×")
	})
}

// presences is a realtime socket that tells, once shown, that Bob is away
// in another workspace, then that he doesn't want to be disturbed in this
// one.
func presences(t *testing.T, shown <-chan struct{}) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		<-shown
		for _, p := range [][2]string{
			{"0199a000-0000-7000-8000-000000000099", "away"}, {testhelpers.TeamID, "dnd"},
		} {
			assert.NoError(t, c.WriteJSON(map[string]any{
				"type": realtime.FramePresence, "workspace": p[0],
				"data": map[string]any{"user": bobID, "status": p[1]},
			}))
		}
		_, _, _ = c.ReadMessage() // Until bp leaves.
	}
}

// loop runs the commands of a live view beside it, as Bubble Tea does:
// some only end with the view.
type loop struct {
	*user

	msgs chan tea.Msg
	done chan struct{}
}

func (l *loop) start(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		select {
		case l.msgs <- cmd():
		case <-l.done:
		}
	}()
}

// until handles what comes until the direct chat shows mark.
func (l *loop) until(mark string) {
	l.t.Helper()
	l.wait(mark, func() bool {
		line := direct(l.screen())
		require.NotContains(l.t, line, "○", "of another workspace")
		return strings.Contains(line, mark)
	})
}

// wait handles what comes until done, which what names.
func (l *loop) wait(what string, done func() bool) {
	l.t.Helper()
	limit := time.After(10 * time.Second)
	for !done() {
		select {
		case msg := <-l.msgs:
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, cmd := range batch {
					l.start(cmd)
				}
				continue
			}
			_, next := l.v.Update(msg)
			l.start(next)
		case <-limit:
			require.Fail(l.t, "never shown", what)
		}
	}
}
