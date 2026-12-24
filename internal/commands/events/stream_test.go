package events_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"busypeople.tech/server/pkg/realtime"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/events"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

// sends is a socket that sends frames, then ends the session.
func sends(frames ...realtime.Frame) func(c *websocket.Conn) {
	return func(c *websocket.Conn) {
		for _, f := range frames {
			_ = c.WriteJSON(f)
		}
		_ = c.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(realtime.CloseSessionEnded, "signed_out"))
		_, _, _ = c.ReadMessage()
	}
}

func TestStream(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, events.Command)
	f.Realtime(t, sends(
		realtime.Frame{
			Type: "project.event", Workspace: testhelpers.TeamID,
			Data: json.RawMessage(`{"type":"task.updated","data":{"id":"t1"}}`),
		},
		realtime.Frame{Type: "project.event", Workspace: "0199a000-0000-7000-8000-000000000002"},
		realtime.Frame{Type: "chat.event", Workspace: testhelpers.TeamID, Chat: "c1", Seq: 4},
		realtime.Frame{Type: "document.steps", Workspace: testhelpers.TeamID},
		realtime.Frame{Type: "user.updated"},
	))

	code, stdout, stderr := f.Run(t, "--jsonl", "ev", "stream")
	assert.Equal(t, exitcode.Unauthenticated, code, stderr)
	var got []string
	for line := range strings.Lines(stdout) {
		var fr realtime.Frame
		require.NoError(t, json.Unmarshal([]byte(line), &fr))
		got = append(got, fr.Type)
	}
	assert.Equal(t, []string{"project.event", "chat.event", "document.steps", "user.updated"}, got,
		"not the other workspace's")
	assert.Contains(t, stdout, `"id":"t1"`)

	code, stdout, _ = f.Run(t, "-q", "ev", "watch", "--kind", "document", "--kind", "chat.event")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Equal(t, "chat.event\ndocument.steps\n", stdout)

	_, stdout, _ = f.Run(t, "ev", "stream", "--kind", "chat")
	assert.Regexp(t, `^KIND\tTIME\tCONTENT\nchat.event\t\d\d:\d\d:\d\d\t\{"chat":"c1","seq":4\}\n$`, stdout)
}

// A connection lost is told: its events are missing.
func TestStreamAgain(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, events.Command)
	var connections atomic.Int32
	end := sends()
	f.Realtime(t, func(c *websocket.Conn) {
		if connections.Add(1) == 2 {
			end(c)
			return
		}
		_ = c.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(realtime.CloseRemoved, "removed"))
		_, _, _ = c.ReadMessage()
	})
	code, stdout, stderr := f.Run(t, "--jsonl", "ev", "stream")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "Not connected (")
	assert.Contains(t, stderr, "Connected again: the events sent meanwhile are missing.")
}

func TestStreamRefused(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, events.Command)
	f.Answer("POST /realtime/tickets", http.StatusNotImplemented,
		map[string]any{"type": "NoRealtime", "message": "none"})
	code, _, stderr := f.Run(t, "ev", "stream")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "runs without realtime")

	for want, args := range map[string][]string{
		"use --jsonl":                            {"--json", "ev", "stream"},
		"no realtime event is of kind projet":    {"ev", "stream", "--kind", "projet"},
		"no realtime event is of kind document.": {"ev", "stream", "--kind", "document.step"},
		"takes no argument":                      {"ev", "stream", "document"},
	} {
		code, _, stderr = f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code)
		assert.Contains(t, stderr, want)
	}
}
