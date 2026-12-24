package httplog_test

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/httplog"
)

type answer func(*http.Request) (*http.Response, error)

func (f answer) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestTransport(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	transport := &httplog.Transport{Out: &out, Next: answer(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			Proto: "HTTP/1.1", Status: "201 Created", StatusCode: http.StatusCreated,
			Header: http.Header{"Set-Cookie": {"s=secret"}, "X-Id": {"7"}}, Request: req,
		}, nil
	})}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://api.example.com/tasks", http.NoBody)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Cookie", "s=secret")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Busypeople-Device", "secret%20laptop")
	res, err := transport.RoundTrip(req)
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, res.StatusCode)

	log := out.String()
	assert.NotContains(t, log, "secret")
	want := "> POST https://api.example.com/tasks\n" +
		"> Accept: application/json\n> Authorization: Bearer ***\n> Cookie: ***\n> X-Busypeople-Device: ***\n< HTTP/1.1 201 Created ("
	assert.True(t, strings.HasPrefix(log, want), log)
	assert.Contains(t, log, "< Set-Cookie: ***\n< X-Id: 7\n")
}

func TestTransportError(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	failure := errors.New("connection refused")
	transport := &httplog.Transport{Out: &out, Next: answer(func(*http.Request) (*http.Response, error) {
		return nil, failure
	})}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://api.example.com/", http.NoBody)
	require.NoError(t, err)
	_, err = transport.RoundTrip(req)
	require.ErrorIs(t, err, failure)
	assert.Contains(t, out.String(), "< connection refused (")
}
