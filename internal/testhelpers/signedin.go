package testhelpers

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/auth"
	"busypeople.tech/cli/internal/exitcode"
)

// SignedIn is bp signed in to the seeded workspace team of a fake
// instance (Instance.Seed), with the commands of a test.
type SignedIn struct {
	Instance *Instance
	Sys      System
	Env      map[string]string

	commands []app.CommandFunc
	mu       sync.Mutex
	calls    []Call
	bodies   []string
	answers  map[string]given
}

// Call is a request Answer recorded: its method, path, query and JSON body,
// without its null fields (the generated client sends null for "not
// given", as the server reads it).
type Call struct {
	Method, Path, Query string
	Body                map[string]any
}

// given is what a route gives: see SignedIn.Answer.
type given struct {
	status int
	out    any
}

// SignIn seeds a fake instance and signs in to its workspace team, with
// bp auth and commands.
func SignIn(t *testing.T, commands ...app.CommandFunc) *SignedIn {
	t.Helper()
	in := NewInstance(t)
	in.Seed()
	return signIn(t, in, append([]app.CommandFunc{auth.Command}, commands...))
}

// OtherMachine is bp on another machine of the same user, signed in to the
// same instance: its own files and keychain.
func (s *SignedIn) OtherMachine(t *testing.T) *SignedIn {
	t.Helper()
	return signIn(t, s.Instance, s.commands)
}

// Run runs bp -n with args, and returns its exit code, stdout and stderr.
func (s *SignedIn) Run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return RunSystem(t, s.Sys, s.Env, s.commands, append([]string{"-n"}, args...)...)
}

// Answer records the requests of pattern and answers them with status and
// out, or no body when out is nil. An out that is a func(*http.Request)
// any gives the answer to each request. Answering a pattern again replaces
// its answer.
func (s *SignedIn) Answer(pattern string, status int, out any) {
	s.mu.Lock()
	_, known := s.answers[pattern]
	s.answers[pattern] = given{status: status, out: out}
	s.mu.Unlock()
	if known {
		return
	}
	s.Instance.Handle(pattern, func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(data, &body)
		for key, value := range body {
			if value == nil {
				delete(body, key)
			}
		}
		if len(body) == 0 {
			body = nil
		}
		s.mu.Lock()
		s.calls = append(s.calls, Call{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Body: body})
		s.bodies = append(s.bodies, string(data))
		a := s.answers[pattern]
		s.mu.Unlock()
		if a.out == nil {
			w.WriteHeader(a.status)
			return
		}
		if of, ok := a.out.(func(r *http.Request) any); ok {
			writeJSON(w, a.status, of(r))
			return
		}
		writeJSON(w, a.status, a.out)
	})
}

// Realtime gives the instance a realtime socket: serve gets each
// connection, closed when it returns. It signs in again, the API then being
// at an address the socket reaches.
func (s *SignedIn) Realtime(t *testing.T, serve func(c *websocket.Conn)) {
	t.Helper()
	s.Instance.mu.Lock()
	s.Instance.realtime = serve
	s.Instance.mu.Unlock()
	s.Answer("POST /realtime/tickets", http.StatusCreated,
		map[string]any{"ticket": ticket, "expires_at": "2099-01-01T00:00:00Z"})
	code, _, stderr := s.Run(t, "auth", "ws", "http://team.example.com")
	require.Equal(t, exitcode.OK, code, stderr)
}

// Calls returns the requests Answer recorded, in order.
func (s *SignedIn) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Call(nil), s.calls...)
}

// Bodies returns the bodies of the requests Answer recorded, as sent:
// for a route that tells a null field from a missing one.
func (s *SignedIn) Bodies() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.bodies...)
}

func signIn(t *testing.T, in *Instance, commands []app.CommandFunc) *SignedIn {
	t.Helper()
	s := &SignedIn{
		Instance: in,
		Sys:      System{Transport: in.Transport(), OpenURL: in.Browser(), Keyring: &Keyring{}},
		Env:      map[string]string{"BP_CONFIG_DIR": t.TempDir(), "BP_CACHE_DIR": t.TempDir()},
		commands: commands,
		answers:  map[string]given{},
	}
	code, _, stderr := s.Run(t, "auth", "ws", "http://team.example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	return s
}
