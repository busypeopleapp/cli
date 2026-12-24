package session_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/session"
)

func TestStallTransport(t *testing.T) {
	t.Parallel()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flush := http.NewResponseController(w)
		switch r.URL.Path {
		case "/slow":
			// Longer than the timeout in all, never still for that long.
			for range 6 {
				_, _ = io.WriteString(w, "x")
				_ = flush.Flush()
				time.Sleep(100 * time.Millisecond)
			}
		case "/silent":
			<-done
		case "/stuck":
			_, _ = io.WriteString(w, "x")
			_ = flush.Flush()
			<-done
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(done) })
	client := &http.Client{
		Transport: &session.StallTransport{Next: srv.Client().Transport, Timeout: 400 * time.Millisecond},
	}
	get := func(t *testing.T, path string) (string, error) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+path, strings.NewReader("body"))
		require.NoError(t, err)
		res, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = res.Body.Close() }()
		data, err := io.ReadAll(res.Body)
		return string(data), err
	}

	body, err := get(t, "/slow")
	require.NoError(t, err)
	assert.Equal(t, "xxxxxx", body)

	_, err = get(t, "/silent")
	require.ErrorIs(t, err, session.ErrStalled)

	body, err = get(t, "/stuck")
	require.ErrorIs(t, err, session.ErrStalled)
	assert.Equal(t, "x", body)
}
