package chatview_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"busypeople.tech/server/pkg/realtime"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
)

// dim starts a text in the terminal's dim style.
const dim = "\x1b[2;"

// shownDim tells whether the line of the screen holding text is dim, from its
// first word to its last.
func (u *user) shownDim(text string) bool {
	u.t.Helper()
	for line := range strings.Lines(u.v.View().Content) {
		if !strings.Contains(ansi.Strip(line), text) {
			continue
		}
		_, line, _ = strings.Cut(line, "│")
		styles := 0
		for part := range strings.SplitSeq(line, "\x1b[") {
			params, shown, _ := strings.Cut(part, "m")
			if strings.TrimSpace(ansi.Strip(shown)) == "" {
				continue
			}
			if !strings.HasPrefix(params, "2;") {
				return false
			}
			styles++
		}
		return styles > 0
	}
	require.Fail(u.t, "not on the screen", text)
	return false
}

// dimming is general, its last message one of a bot with a button, dimmed.
func dimming() *server {
	s := general()
	s.bot, s.colors = true, true
	s.add(5, bobID, "~~Asked~~ **Done** by <@"+bobID+">, `ok` then", map[string]any{"payload": map[string]any{
		"dimmed": true,
		"actions": []any{
			action("Reopen", map[string]any{"type": "callback", "key": "reopen"}, nil),
		},
	}})
	return s
}

func TestDimmed(t *testing.T) {
	t.Parallel()
	s := dimming()
	with(t, s, func(u *user) {
		for _, text := range []string{"· 5", "Asked Done by @Bob Martin", "[1] Reopen"} {
			assert.True(t, u.shownDim(text), text)
		}
		assert.False(t, u.shownDim("· 4"))
		assert.False(t, u.shownDim("Lunch?"))
	})
}

// A message is dimmed, then shown as usual again, as the socket tells it.
func TestDimmedLive(t *testing.T) {
	t.Parallel()
	changed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		for range changed {
			assert.NoError(t, c.WriteJSON(map[string]any{
				"type": realtime.FrameChatEvent, "workspace": testhelpers.TeamID, "chat": generalID,
			}))
		}
	}))
	t.Cleanup(srv.Close)
	s := dimming()
	s.socket = srv.URL
	payload, _ := s.find(id(5))["payload"].(map[string]any)
	with(t, s, func(u *user) {
		l := &loop{user: u, msgs: make(chan tea.Msg), done: make(chan struct{})}
		defer close(l.done)
		defer close(changed)
		l.start(u.v.Init())
		shown := func(dimmed bool) func() bool {
			return func() bool {
				return strings.Contains(u.screen(), "Asked Done by @Bob Martin") &&
					u.shownDim("· 5") == dimmed && u.shownDim("Asked Done") == dimmed
			}
		}
		l.wait("dimmed", shown(true))
		for _, dimmed := range []bool{false, true} {
			s.mu.Lock()
			payload["dimmed"] = dimmed
			s.mu.Unlock()
			changed <- struct{}{}
			l.wait("changed", shown(dimmed))
		}
	})
}

// The message selected shows as usual, and its buttons work.
func TestDimmedSelected(t *testing.T) {
	t.Parallel()
	s := dimming()
	with(t, s, func(u *user) {
		u.press(tea.KeyEscape)
		assert.Contains(t, u.screen(), "▌ Bob Martin")
		assert.False(t, u.shownDim("· 5"))
		assert.False(t, u.shownDim("Asked Done"))
		s.calls = nil
		u.press('a', '1')
		assert.Equal(t, "POST /messages/"+id(5)+"/actions reopen", s.calls[0])
		u.press(tea.KeyUp)
		assert.True(t, u.shownDim("· 5"))
		assert.True(t, u.shownDim("Asked Done"))
	})
}

func TestDimmedThread(t *testing.T) {
	t.Parallel()
	s := dimming()
	s.add(6, bobID, "Noted", map[string]any{"thread_root": id(5), "payload": map[string]any{"dimmed": true}})
	s.add(7, bobID, "Next", map[string]any{"thread_root": id(5)})
	with(t, s, func(u *user) {
		u.press(tea.KeyEscape, tea.KeyEnter)
		assert.Contains(t, u.screen(), "Thread of 5")
		assert.True(t, u.shownDim("Asked Done"))
		assert.True(t, u.shownDim("Noted"))
		assert.False(t, u.shownDim("Next"))
	})
}

// Only true dims, only for a bot, and only with colors.
func TestNotDimmed(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(s *server, payload map[string]any){
		"a person's": func(s *server, _ map[string]any) { s.bot = false },
		"false":      func(_ *server, payload map[string]any) { payload["dimmed"] = false },
		"a text":     func(_ *server, payload map[string]any) { payload["dimmed"] = "true" },
		"no colors":  func(s *server, _ map[string]any) { s.colors = false },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := dimming()
			payload, _ := s.find(id(5))["payload"].(map[string]any)
			change(s, payload)
			with(t, s, func(u *user) {
				assert.Contains(t, u.screen(), "Reopen")
				assert.NotContains(t, u.v.View().Content, dim)
				assert.False(t, strings.ContainsAny(u.v.View().Content, "\x1c\x1d"))
			})
		})
	}
}
