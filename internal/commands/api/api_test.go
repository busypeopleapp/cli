package api_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/api"
	"busypeople.tech/cli/internal/commands/auth"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

var commands = []app.CommandFunc{auth.Command, api.Command}

// seen is the last request a route got.
type seen struct {
	mu      sync.Mutex
	method  string
	uri     string
	body    string
	headers http.Header
}

func (s *seen) record(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, _ := io.ReadAll(r.Body)
	s.method, s.uri, s.body, s.headers = r.Method, r.URL.RequestURI(), string(data), r.Header.Clone()
}

type fixture struct {
	in   *testhelpers.Instance
	sys  testhelpers.System
	env  map[string]string
	last *seen
}

// signedIn signs in to team.example.com, whose API answers /echo with
// what it got, /projects with a list of 250 projects in pages, and
// /missing with a 404.
func signedIn(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{in: testhelpers.NewInstance(t), env: map[string]string{"BP_CONFIG_DIR": t.TempDir()}, last: &seen{}}
	f.in.InstanceAdmin = true
	f.sys = testhelpers.System{Transport: f.in.Transport(), OpenURL: f.in.Browser(), Keyring: &testhelpers.Keyring{}}
	f.in.Handle("/echo", func(w http.ResponseWriter, r *http.Request) {
		f.last.record(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"zeta":1,"alpha":"%s"}`, r.Method)
	})
	f.in.Handle("GET /projects", func(w http.ResponseWriter, r *http.Request) {
		f.last.record(r)
		start, end := 0, 99
		if rng := r.Header.Get("Range"); rng != "" {
			span := strings.TrimPrefix(rng, "items=")
			first, last, _ := strings.Cut(span, "-")
			start, _ = strconv.Atoi(first)
			end, _ = strconv.Atoi(last)
		}
		end = min(end, 249)
		items := make([]map[string]any, 0, end-start+1)
		for i := start; i <= end; i++ {
			items = append(items, map[string]any{"id": fmt.Sprintf("p%03d", i), "name": fmt.Sprintf("Project %d", i)})
		}
		w.Header().Set("Content-Range", fmt.Sprintf("items=%d-%d/250", start, end))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"list": items})
	})
	f.in.Handle("GET /text", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "plain words")
	})
	f.in.Handle("GET /missing", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"type":"NotFound","message":"no such thing"}`)
	})
	code, _, stderr := f.run(t, "-n", "auth", "ws", "http://team.example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	return f
}

func (f *fixture) run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return testhelpers.RunSystem(t, f.sys, f.env, commands, args...)
}

func TestGet(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.run(t, "-n", "api", "ws", "get", "/echo?a=1", "-Q", "b=x,y", "-H", "X-Test: yes")
	require.Equal(t, exitcode.OK, code, stderr)
	// The server's order of the keys is kept.
	assert.Equal(t, []string{"{", `  "zeta": 1,`, `  "alpha": "GET"`, "}", ""}, strings.Split(stdout, "\n"))
	assert.Equal(t, "200 OK\n", stderr)
	assert.Equal(t, http.MethodGet, f.last.method)
	assert.Equal(t, "/echo?a=1&b=x%2Cy", f.last.uri, "-Q values keep their commas")
	assert.Equal(t, "yes", f.last.headers.Get("X-Test"))
	assert.Equal(t, testhelpers.TeamID, f.last.headers.Get("X-Busypeople-Workspace"))
	assert.True(t, strings.HasPrefix(f.last.headers.Get("Authorization"), "Bearer "))

	// The method defaults to GET.
	code, _, stderr = f.run(t, "-n", "api", "ws", "/echo")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, http.MethodGet, f.last.method)
}

func TestBody(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, _, stderr := f.run(
		t,
		"-n",
		"api",
		"ws",
		"/echo",
		"-f",
		"name=Website, new",
		"-f",
		"private:=true",
		"-f",
		"owner.name=Ana",
		"-f",
		"owner.age:=36",
		"-f",
		"count=12",
	)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, http.MethodPost, f.last.method, "a body makes it a POST")
	assert.JSONEq(t, `{"name":"Website, new","private":true,"owner":{"name":"Ana","age":36},"count":"12"}`, f.last.body)
	assert.Equal(t, "application/json", f.last.headers.Get("Content-Type"))

	file := filepath.Join(t.TempDir(), "body.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"from":"file"}`), 0o600))
	code, _, stderr = f.run(t, "-n", "api", "ws", "PATCH", "/echo", "-d", "@"+file)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, http.MethodPatch, f.last.method)
	assert.JSONEq(t, `{"from":"file"}`, f.last.body)

	f.sys.Stdin = `{"from":"stdin"}`
	code, _, stderr = f.run(t, "-n", "api", "ws", "PUT", "/echo", "-d", "-")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.JSONEq(t, `{"from":"stdin"}`, f.last.body)
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	for _, tc := range []struct {
		args   []string
		stderr string
	}{
		{[]string{}, "give a method and a path"},
		{[]string{"FETCH", "/echo"}, "FETCH is not a method"},
		{[]string{"echo"}, "must start with /"},
		{[]string{"GET", "/saas/instances"}, "/saas routes"},
		{[]string{"GET", "/echo", "-f", "a=1"}, "GET sends no body"},
		{[]string{"/echo", "-d", "{nope"}, "not valid JSON"},
		{[]string{"/echo", "-d", "{}", "-f", "a=1"}, "not both"},
		{[]string{"/echo", "-f", "a:=nope"}, "the value of a is not JSON"},
		{[]string{"/echo", "-f", "a=1", "-f", "a.b=2"}, "clashes"},
		{[]string{"/echo", "-f", "nothing"}, "not key=value"},
		{[]string{"/echo", "-Q", "nothing"}, "not key=value"},
		{[]string{"/echo", "-H", "nothing"}, "not Key: value"},
		{[]string{"POST", "/echo", "--paginate"}, "pages of a GET"},
		{[]string{"GET", "/echo", "-e"}, "GET sends no body"},
		{[]string{"/echo", "-e", "-d", "{}"}, "one of them"},
		// The editor is a prompt: never outside the interactive mode.
		{[]string{"POST", "/projects", "-e"}, "-e opens the editor: run it in a terminal"},
	} {
		code, _, stderr := f.run(t, append([]string{"-n", "api", "ws"}, tc.args...)...)
		assert.Equal(t, exitcode.Usage, code, tc.args)
		assert.Contains(t, stderr, tc.stderr, tc.args)
	}
}

func TestErrorAnswer(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.run(t, "-n", "api", "ws", "/missing")
	assert.Equal(t, exitcode.NotFound, code)
	assert.JSONEq(t, `{"type":"NotFound","message":"no such thing"}`, stdout, "the error's body is printed")
	assert.Contains(t, stderr, "the server answered 404 Not Found")

	f.in.EndSessions()
	code, _, _ = f.run(t, "-n", "api", "ws", "/echo")
	assert.Equal(t, exitcode.Unauthenticated, code)
}

func TestOutputs(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, _ := f.run(t, "-n", "api", "ws", "/echo", "--raw")
	require.Equal(t, exitcode.OK, code)
	asSent(t, stdout)

	code, stdout, _ = f.run(t, "api", "ws", "/text")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, "plain words", stdout, "not JSON: as is")

	code, stdout, stderr := f.run(t, "api", "ws", "/echo", "--jq", ".alpha")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"GET\"\n", stdout)
	assert.Empty(t, stderr, "no status line in the JSON modes")

	code, stdout, _ = f.run(t, "api", "ws", "/echo", "--jsonl")
	require.Equal(t, exitcode.OK, code)
	assert.True(t, strings.HasSuffix(stdout, "}\n"))
	asSent(t, strings.TrimSuffix(stdout, "\n"))

	file := filepath.Join(t.TempDir(), "answer.json")
	code, stdout, stderr = f.run(t, "-n", "api", "ws", "/echo", "-o", file)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "24 bytes written")
	content, err := os.ReadFile(file)
	require.NoError(t, err)
	asSent(t, string(content))
}

func TestPaginate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.run(t, "api", "ws", "/projects", "--paginate", "--jq", ".list | length")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "250\n", stdout)
	assert.Equal(t, "items=200-299", f.last.headers.Get("Range"), "the last page")

	code, stdout, stderr = f.run(t, "api", "ws", "/projects", "--paginate", "--jsonl")
	require.Equal(t, exitcode.OK, code, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 250)
	assert.JSONEq(t, `{"id":"p249","name":"Project 249"}`, lines[249])

	code, _, stderr = f.run(t, "-n", "api", "ws", "/echo", "--paginate")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "/echo is not a list")
}

func TestVerbose(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, _, stderr := f.run(t, "-n", "-v", "api", "ws", "/echo")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "> GET http://api.example.com/echo\n")
	assert.Contains(t, stderr, "> Authorization: Bearer ***\n")
	assert.Contains(t, stderr, "< HTTP/1.1 200 OK")
	assert.Contains(t, stderr, "< Content-Type: application/json\n")
	for _, token := range f.in.Sessions() {
		assert.NotContains(t, stderr, token)
	}
}

func TestAdmin(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, _, stderr := f.run(t, "-n", "api", "adm", "/echo")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Contains(t, stderr, "bp auth instance")

	code, _, stderr = f.run(t, "-n", "auth", "instance", "http://example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	code, _, stderr = f.run(t, "-n", "api", "adm", "/echo")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, f.last.headers.Get("X-Busypeople-Workspace"), "no workspace on the admin host")

	code, _, stderr = f.run(t, "-n", "-w", "admin.example.com", "api", "ws", "/echo")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "use bp api admin")
	code, _, stderr = f.run(t, "-n", "-w", "team", "api", "adm", "/echo")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "not an instance's administration")
}

// asSent checks that s is the answer of /echo to a GET exactly as the
// server wrote it: on one line, its keys in the server's order.
func asSent(t *testing.T, s string) {
	t.Helper()
	assert.JSONEq(t, `{"zeta":1,"alpha":"GET"}`, s)
	assert.NotContains(t, s, " ")
	assert.Less(t, strings.Index(s, "zeta"), strings.Index(s, "alpha"))
}
