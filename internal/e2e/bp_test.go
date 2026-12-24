package e2e_test

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

// machine is bp on a machine of a member: its own files and keychain, the
// real commands, and the stack's network.
type machine struct {
	sys testhelpers.System
	env map[string]string
}

// newMachine is a machine whose bp is signed in as the user of the web
// app w, through it.
func (s *stack) newMachine(t *testing.T, w *web) *machine {
	t.Helper()
	m := &machine{
		sys: testhelpers.System{Transport: s.http.Transport, Keyring: &testhelpers.Keyring{}},
		env: map[string]string{"BP_CONFIG_DIR": t.TempDir(), "BP_CACHE_DIR": t.TempDir()},
	}
	links := make(chan string, 1)
	m.sys.OpenURL = func(link string) error {
		links <- link
		return nil
	}
	signedIn := m.start(t, "auth", "workspace", workspaceURL)
	select {
	case link := <-links:
		w.authorize(t, link)
	case <-signedIn.done:
	}
	signedIn.wait(t)
	return m
}

// run runs bp, which must succeed, and returns its stdout.
func (m *machine) run(t *testing.T, args ...string) string {
	t.Helper()
	return m.runWith(t, "", args...)
}

// runWith is run with something on stdin.
func (m *machine) runWith(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	code, stdout, stderr := m.try(t, stdin, args...)
	require.Equal(t, exitcode.OK, code, "bp %v: %s", args, stderr)
	return stdout
}

func (m *machine) try(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	sys := m.sys
	sys.Stdin = stdin
	return testhelpers.RunSystem(t, sys, m.env, commands.All(), append([]string{"-n"}, args...)...)
}

// command is a run of bp in the background.
type command struct {
	args []string
	// stderr is what it wrote there so far.
	stderr output
	done   chan struct{}
	code   int
}

// start runs bp in the background: wait for it before the test ends.
func (m *machine) start(t *testing.T, args ...string) *command {
	t.Helper()
	c := &command{args: args, done: make(chan struct{})}
	sys := m.sys
	sys.Stderr = &c.stderr
	go func() {
		defer close(c.done)
		c.code, _, _ = testhelpers.RunSystem(t, sys, m.env, commands.All(), append([]string{"-n"}, args...)...)
	}()
	return c
}

// wait waits for the command, which must succeed.
func (c *command) wait(t *testing.T) {
	t.Helper()
	select {
	case <-c.done:
		require.Equal(t, exitcode.OK, c.code, "bp %v: %s", c.args, &c.stderr)
	case <-time.After(webTimeout):
		require.Fail(t, "still running", "bp %v: %s", c.args, &c.stderr)
	}
}

// shows waits for the command to write what pattern matches, and returns
// its group.
func (c *command) shows(t *testing.T, pattern *regexp.Regexp) string {
	t.Helper()
	var found string
	require.EventuallyWithT(t, func(check *assert.CollectT) {
		written := c.stderr.String()
		if m := pattern.FindStringSubmatch(written); assert.NotNil(check, m, written) {
			found = m[1]
		}
	}, webTimeout, pollEvery)
	return found
}

// chatMessage is what bp says of a message in the JSON modes.
type chatMessage struct {
	ID        string     `json:"id"`
	Body      string     `json:"body"`
	Reactions []reaction `json:"reactions"`
	Files     []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"files"`
}

type reaction struct {
	Emoji string `json:"emoji"`
}

// sees waits for bp to read a message with this text in chat, and which is
// as also says when it is not nil, and returns it.
func (m *machine) sees(t *testing.T, chat, body string, also func(chatMessage) bool) chatMessage {
	t.Helper()
	var found chatMessage
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		code, stdout, stderr := m.try(t, "", "--json", "messages", "list", chat)
		if !assert.Equal(c, exitcode.OK, code, stderr) {
			return
		}
		var list []chatMessage
		if !assert.NoError(c, json.Unmarshal([]byte(stdout), &list), stdout) {
			return
		}
		for _, msg := range list {
			if msg.Body == body && (also == nil || also(msg)) {
				found = msg
				return
			}
		}
		assert.Fail(c, "not read", "%s in %s", body, stdout)
	}, webTimeout, pollEvery)
	return found
}

// output is what a command wrote so far.
type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}
