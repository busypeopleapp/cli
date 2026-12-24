package live_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/realtime"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/live"
	"busypeople.tech/cli/internal/session"
)

var errStop = errors.New("stop")

// server is an API with a realtime socket, which hands each connection to
// serve; without realtime when serve is nil.
func server(t *testing.T, serve func(c *websocket.Conn)) live.Watcher {
	t.Helper()
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /monitoring/version", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]string{"version": api.Version})
	})
	mux.HandleFunc("POST /realtime/tickets", func(w http.ResponseWriter, _ *http.Request) {
		if serve == nil {
			answer(w, http.StatusNotImplemented, map[string]string{"type": "NoRealtime", "message": "no realtime"})
			return
		}
		answer(w, http.StatusCreated, map[string]any{"ticket": "T1", "expires_at": time.Now().Add(time.Minute)})
	})
	mux.HandleFunc("GET /realtime", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "T1", r.URL.Query().Get("ticket"))
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		serve(c)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c, err := session.NewClient(t.Context(), srv.Client(), srv.URL, "", "", nil)
	require.NoError(t, err)
	return live.Watcher{
		APIURL: srv.URL, Client: c, HTTP: srv.Client(),
		Match: func(f realtime.Frame) bool { return f.Type == realtime.FrameChatEvent },
		// Long enough that only the socket explains the reads.
		Every: time.Hour,
	}
}

// Each frame matched reads again; the chat not joined is watched.
func TestSocket(t *testing.T) {
	t.Parallel()
	opened := make(chan struct{})
	w := server(t, func(c *websocket.Conn) {
		var watch realtime.Frame
		if !assert.NoError(t, c.ReadJSON(&watch)) { //nolint:testifylint // Not the test's goroutine.
			return
		}
		assert.Equal(t, realtime.FrameChatWatch, watch.Type)
		<-opened
		assert.NoError(t, c.WriteJSON(realtime.Frame{Type: realtime.FramePresence}))
		assert.NoError(t, c.WriteJSON(realtime.Frame{Type: realtime.FrameChatEvent}))
		_, _, _ = c.ReadMessage() // Until bp leaves.
	})
	w.Workspace, w.Chat = uuid.New(), uuid.New()
	reads := 0
	w.Read = func(context.Context) error {
		reads++
		switch reads {
		case 2: // The start, then the connection.
			close(opened)
		case 3:
			return errStop
		}
		return nil
	}
	require.ErrorIs(t, w.Run(t.Context()), errStop)
	assert.Equal(t, 3, reads)
}

// Without realtime, it reads regularly, and what may pass is tried again.
func TestNoRealtime(t *testing.T) {
	t.Parallel()
	w := server(t, nil)
	w.Every = 5 * time.Millisecond
	var reads atomic.Int32
	w.Read = func(context.Context) error {
		switch reads.Add(1) {
		case 2:
			return &api.APIError{Status: http.StatusBadGateway}
		case 4:
			return &api.APIError{Status: http.StatusForbidden}
		}
		return nil
	}
	err := w.Run(t.Context())
	require.ErrorIs(t, err, api.ErrForbidden)
	assert.Equal(t, int32(4), reads.Load())
}

// Ending the context is no error.
func TestStopped(t *testing.T) {
	t.Parallel()
	w := server(t, nil)
	ctx, stop := context.WithCancel(t.Context())
	w.Read = func(context.Context) error {
		stop()
		return ctx.Err()
	}
	require.NoError(t, w.Run(ctx))
}

func stream(w live.Watcher) live.Stream {
	return live.Stream{APIURL: w.APIURL, Client: w.Client, HTTP: w.HTTP}
}

// The frames come in order, a connection lost is opened again, and the
// session's end stops it.
func TestStream(t *testing.T) {
	t.Parallel()
	var connections atomic.Int32
	s := stream(server(t, func(c *websocket.Conn) {
		code := realtime.CloseRemoved
		if connections.Add(1) == 2 {
			code = realtime.CloseSessionEnded
		}
		assert.NoError(t, c.WriteJSON(realtime.Frame{Type: realtime.FramePresence}))
		assert.NoError(t, c.WriteJSON(realtime.Frame{Type: realtime.FrameTyping}))
		assert.NoError(t, c.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(code, "expired")))
		_, _, _ = c.ReadMessage()
	}))
	var got []string
	s.Frame = func(f realtime.Frame) error {
		got = append(got, f.Type)
		return nil
	}
	s.Opened = func(again bool) { got = append(got, map[bool]string{false: "opened", true: "again"}[again]) }
	s.Closed = func(error, time.Duration) {
		got = append(got, "closed")
	}
	require.ErrorIs(t, s.Run(t.Context()), realtime.ErrSessionEnded)
	assert.Equal(t, []string{"opened", "presence", "typing", "closed", "again", "presence", "typing"}, got)
}

// An error of Frame ends it, and no frame comes after.
func TestStreamFrameFails(t *testing.T) {
	t.Parallel()
	s := stream(server(t, func(c *websocket.Conn) {
		assert.NoError(t, c.WriteJSON(realtime.Frame{Type: realtime.FramePresence}))
		assert.NoError(t, c.WriteJSON(realtime.Frame{Type: realtime.FramePresence}))
		_, _, _ = c.ReadMessage()
	}))
	frames := 0
	s.Frame = func(realtime.Frame) error {
		frames++
		return errStop
	}
	require.ErrorIs(t, s.Run(t.Context()), errStop)
	assert.Equal(t, 1, frames)
}

func TestStreamStops(t *testing.T) {
	t.Parallel()
	s := stream(server(t, nil))
	require.ErrorIs(t, s.Run(t.Context()), realtime.ErrNoRealtime)

	s = stream(server(t, func(c *websocket.Conn) { _, _, _ = c.ReadMessage() }))
	ctx, stop := context.WithCancel(t.Context())
	s.Opened = func(bool) { stop() }
	require.NoError(t, s.Run(ctx), "ending the context is no error")
}
