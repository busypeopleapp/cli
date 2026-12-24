package agenda_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"busypeople.tech/server/pkg/realtime"
	tea "charm.land/bubbletea/v2"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/agenda"
	"busypeople.tech/cli/internal/testhelpers"
)

// The events are read again when a calendar of the workspace changes.
func TestChanges(t *testing.T) {
	t.Parallel()
	change := make(chan string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		for workspace := range change {
			assert.NoError(t, c.WriteJSON(realtime.Frame{Type: realtime.FrameCalendarEvent, Workspace: workspace}))
		}
	}))
	t.Cleanup(srv.Close)
	on(t, agenda.Week, srv.URL, func(u *user, f *testhelpers.SignedIn) {
		l := &loop{user: u, f: f, msgs: make(chan tea.Msg), done: make(chan struct{})}
		defer close(l.done)
		l.start(u.v.Init())
		l.wait(2) // At the start, and once the socket is open.
		change <- testhelpers.TeamID
		l.wait(3)
		close(change)
	})
}

// loop runs the commands of a live view beside it, as Bubble Tea does:
// some only end with the view.
type loop struct {
	*user

	f    *testhelpers.SignedIn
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

// wait handles what comes until the events were read n times.
func (l *loop) wait(n int) {
	l.t.Helper()
	limit := time.After(10 * time.Second)
	for reads(l.f) < n {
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
			require.Fail(l.t, "not read again")
		}
	}
}
