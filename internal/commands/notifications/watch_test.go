package notifications_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"busypeople.tech/server/pkg/realtime"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/notifications"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

// watched is an inbox whose first read holds one notification, and the next
// ones two more; the session then ends. Its socket keeps
// announcing notifications.
func watched(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, notifications.Command)
	at := func(id, kind, created string, data map[string]any) map[string]any {
		n := notification(id, kind, bob, data, nil)
		n["created_at"] = created
		return n
	}
	before := at(first, "task.comment", "2026-12-20T10:00:00Z", map[string]any{"reason": "mention"})
	reads := 0
	f.Instance.Handle("GET /notifications", func(w http.ResponseWriter, _ *http.Request) {
		reads++
		w.Header().Set("Content-Type", "application/json")
		list := []any{before}
		switch reads {
		case 1:
		case 2, 3:
			list = []any{
				at(third, "calendar.answer", "2026-12-20T10:02:00Z", map[string]any{"answer": "declined"}),
				at(second, "calendar.answer", "2026-12-20T10:01:00Z", map[string]any{"answer": "accepted"}),
				before,
				// Listed since another one was deleted, not new.
				at(fourth, "task.comment", "2026-12-01T10:00:00Z", map[string]any{}),
			}
		default:
			reads = 0 // For the next run.
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"type": "Forbidden", "message": "no"}`))
			return
		}
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"list": list}))
	})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user_id": bob, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
	}})
	f.Realtime(t, func(c *websocket.Conn) {
		for c.WriteJSON(realtime.Frame{Type: realtime.FrameNotification, Workspace: testhelpers.TeamID}) == nil {
			time.Sleep(5 * time.Millisecond)
		}
	})
	return f
}

func TestWatchUsage(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	for want, args := range map[string][]string{
		"use --jsonl":       {"--json", "n", "watch"},
		"takes no argument": {"n", "w", "extra"},
	} {
		code, _, stderr := f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code)
		assert.Contains(t, stderr, want)
	}
}

// Only what comes after it started is printed, once, the oldest first.
func TestWatch(t *testing.T) {
	t.Parallel()
	f := watched(t)
	code, stdout, stderr := f.Run(t, "--jsonl", "n", "watch")
	require.Equal(t, exitcode.Forbidden, code, stderr)
	var got []string
	for line := range strings.Lines(stdout) {
		var n struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &n))
		got = append(got, n.ID+" "+n.Text)
	}
	assert.Equal(t, []string{second + " Bob Martin accepted an event", third + " Bob Martin declined an event"}, got)
}
