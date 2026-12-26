package licences_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/charmbracelet/x/exp/golden"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	command "busypeople.tech/cli/internal/commands/licences"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/licences"
	"busypeople.tech/cli/internal/testhelpers"
)

// served are the packages of the fake server, beside the first one of bp's.
var served = []licences.Licence{
	{
		Name: "example-ui", Version: "5.1.0", Licence: "Apache-2.0 AND MIT",
		Source: "https://example.com/ui", Modification: "Loads another file.", Text: "Apache License\n\nNotice\n",
	},
	{Name: "example.com/queue", Version: "v1.2.3", Licence: "MPL-2.0", Text: "Mozilla <Public> License\n"},
}

// shared is a package bp ships, which the fake server ships too.
func shared(t *testing.T) licences.Licence {
	t.Helper()
	list, err := licences.All()
	require.NoError(t, err)
	return list[0]
}

// signedIn is bp signed in to an instance that serves its packages; the
// counter is of its requests to /licences.
func signedIn(t *testing.T) (*testhelpers.SignedIn, *atomic.Int32) {
	t.Helper()
	f := testhelpers.SignIn(t, command.Command)
	both := shared(t)
	both.Version, both.Text = strings.TrimPrefix(both.Version, "v"), both.Text+"\n"
	body, err := json.Marshal(map[string]any{"licences": append([]licences.Licence{both}, served...)})
	require.NoError(t, err)
	calls := &atomic.Int32{}
	f.Instance.HandlePublic("GET /licences", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Empty(t, r.Header.Get("Authorization"), "a public route")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	return f, calls
}

func listed(t *testing.T, stdout string) []licences.Listed {
	t.Helper()
	var list []licences.Listed
	require.NoError(t, json.Unmarshal([]byte(stdout), &list), stdout)
	return list
}

func TestBoth(t *testing.T) {
	t.Parallel()
	f, _ := signedIn(t)
	code, stdout, stderr := f.Run(t, "--json", "licences")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, stderr)
	list := listed(t, stdout)
	own, err := licences.All()
	require.NoError(t, err)
	assert.Len(t, list, len(own)+len(served), "every package, the shared one once")
	i := slices.IndexFunc(list, func(l licences.Listed) bool { return l.Name == own[0].Name })
	assert.Equal(t, licences.Listed{Licence: own[0], Origins: []licences.Origin{"cli", "server"}}, list[i])

	code, stdout, _ = f.Run(t, "licenses")
	require.Equal(t, exitcode.OK, code)
	assert.Len(t, strings.Split(strings.TrimSpace(stdout), "\n"), len(list)+1, "no limit in plain mode either")
	assert.Contains(t, stdout, own[0].Name+"\t"+own[0].Version+"\t"+own[0].Licence+"\tbp, server\n")
}

// Only the packages of the fake server: the versions of bp's own change with
// each update.
func TestGolden(t *testing.T) {
	t.Parallel()
	f, _ := signedIn(t)
	for name, args := range map[string][]string{
		"plain": {"licences", "--name", "EXAMPLE"},
		"json":  {"--json", "licences", "--name", "example"},
		"jsonl": {"--jsonl", "licences", "--server", "--name", "example"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			code, stdout, stderr := f.Run(t, args...)
			require.Equal(t, exitcode.OK, code, stderr)
			golden.RequireEqual(t, []byte(stdout))
		})
	}
}

func TestFlags(t *testing.T) {
	t.Parallel()
	f, calls := signedIn(t)
	both := shared(t)
	count := func(args ...string) []licences.Listed {
		code, stdout, stderr := f.Run(t, append([]string{"--json", "licences"}, args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Empty(t, stderr)
		return listed(t, stdout)
	}
	own, err := licences.All()
	require.NoError(t, err)

	assert.Len(t, count("--cli"), len(own))
	assert.Empty(t, count("--cli", "--name", "example-ui"))
	assert.NotNil(t, count("--cli", "--name", "example-ui"), "an empty array")
	assert.Zero(t, calls.Load(), "--cli asks the server nothing")

	assert.Len(t, count("--server"), len(served)+1)
	assert.Len(t, count("--cli", "--server"), len(own)+len(served))
	named := count("--cli", "--server", "--name", strings.ToUpper(both.Name))
	require.Len(t, named, 1)
	assert.Len(t, named[0].Origins, 2)
	assert.Len(t, count("--server", "--name", "queue"), 1)

	code, _, _ := f.Run(t, "licences", "react")
	assert.Equal(t, exitcode.Usage, code)
}

// The list is public: neither an ended session nor a lost token closes it.
func TestSessionEnded(t *testing.T) {
	t.Parallel()
	f, calls := signedIn(t)
	f.Instance.EndSessions()
	f.Sys.Keyring = &testhelpers.Keyring{}
	code, stdout, stderr := f.Run(t, "licences", "--server", "--name", "example")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "example-ui")
	code, _, stderr = f.Run(t, "-w", "team.example.com", "licences", "--server")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, int32(2), calls.Load())
}

// Without any sign-in, bp's own packages, and no request: Run refuses them.
func TestNoSignIn(t *testing.T) {
	t.Parallel()
	run := func(args ...string) (int, string, string) {
		return testhelpers.Run(t, nil, []app.CommandFunc{command.Command}, args...)
	}
	own, err := licences.All()
	require.NoError(t, err)
	code, stdout, stderr := run("--json", "licences")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Len(t, listed(t, stdout), len(own))
	assert.Contains(t, stderr, "The server's packages are missing: not signed in")

	code, stdout, stderr = run("licences", "--cli")
	require.Equal(t, exitcode.OK, code)
	assert.NotEmpty(t, stdout)
	assert.Empty(t, stderr)

	code, stdout, stderr = run("licences", "--server")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "not signed in")

	code, _, stderr = run("-w", "other.example.com", "licences", "--server")
	assert.Equal(t, exitcode.NotFound, code)
	assert.NotContains(t, stderr, "no network", "an address not signed in to isn't asked")
}

func TestServerFails(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(f *testhelpers.SignedIn)
		code   int
		want   string
	}{
		"without the route": {
			func(*testhelpers.SignedIn) {}, exitcode.ServerTooOld, "the server of team.example.com is too old",
		},
		"another version": {
			func(f *testhelpers.SignedIn) { f.Instance.Version = "v1.2.0" }, exitcode.ServerTooOld, "runs BusyPeople v1.2.0",
		},
		"down": {
			func(f *testhelpers.SignedIn) { f.Sys.Transport = nil }, exitcode.Failure, "failed to connect",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := testhelpers.SignIn(t, command.Command)
			c.change(f)
			code, stdout, stderr := f.Run(t, "licences")
			assert.Equal(t, exitcode.OK, code)
			assert.Contains(t, stdout, "Go standard library")
			assert.Contains(t, stderr, "The server's packages are missing: ")
			assert.Contains(t, stderr, c.want)

			code, stdout, stderr = f.Run(t, "licences", "--server")
			assert.Equal(t, c.code, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, c.want)
		})
	}
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f, calls := signedIn(t)
	code, stdout, _ := f.Run(t, "licences", "--name", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "SecLists")
	assert.NotContains(t, stdout, "example-ui")
	assert.Zero(t, calls.Load())
	_, stdout, _ = f.Run(t, "licences", "--s", "--generate-shell-completion")
	assert.Contains(t, stdout, "--server")
}
