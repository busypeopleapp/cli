package doctor_test

import (
	"encoding/json"
	"testing"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/auth"
	"busypeople.tech/cli/internal/commands/doctor"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

var remoteCommands = []app.CommandFunc{auth.Command, doctor.Command}

// signedIn signs in to team.example.com and to the instance's
// administration, in a healthy setup.
func signedIn(t *testing.T) (*testhelpers.Instance, testhelpers.System, map[string]string) {
	t.Helper()
	in := testhelpers.NewInstance(t)
	in.InstanceAdmin = true
	sys := testhelpers.System{Transport: in.Transport(), OpenURL: in.Browser(), Keyring: &testhelpers.Keyring{}}
	env := healthy(t)
	for _, args := range [][]string{{"auth", "ws", "http://team.example.com"}, {"auth", "instance", "http://example.com"}} {
		code, _, stderr := testhelpers.RunSystem(t, sys, env, remoteCommands, append([]string{"-n"}, args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
	}
	return in, sys, env
}

func remote(t *testing.T, sys testhelpers.System, env map[string]string) (int, map[string]check) {
	t.Helper()
	code, stdout, _ := testhelpers.RunSystem(t, sys, env, remoteCommands, "doctor", "--json")
	var checks []check
	require.NoError(t, json.Unmarshal([]byte(stdout), &checks), stdout)
	byID := map[string]check{}
	for _, c := range checks {
		byID[c.ID] = c
	}
	return code, byID
}

func TestRemoteHealthy(t *testing.T) {
	t.Parallel()
	_, sys, env := signedIn(t)
	code, checks := remote(t, sys, env)
	require.Equal(t, exitcode.OK, code, checks)
	assert.Equal(
		t,
		check{ID: "server.api.example.com", Status: "ok", Detail: "BusyPeople " + api.Version},
		checks["server.api.example.com"],
	)
	assert.Equal(t, "ok", checks["clock.api.example.com"].Status)
	assert.Equal(t, "ok", checks["session.team.example.com"].Status)
	assert.Contains(t, checks["session.team.example.com"].Detail, "ada@example.com, until ")
	assert.Equal(t, "ok", checks["session.admin.example.com"].Status)
}

func TestNotSignedIn(t *testing.T) {
	t.Parallel()
	code, checks, _ := run(t, healthy(t))
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, "skipped", checks["sessions"].Status)
	assert.Contains(t, checks["sessions"].Hint, "bp auth workspace")
}

func TestSessionEnded(t *testing.T) {
	t.Parallel()
	in, sys, env := signedIn(t)
	in.EndSessions()
	code, checks := remote(t, sys, env)
	assert.Equal(t, exitcode.Failure, code)
	assert.Equal(t, check{
		ID: "session.team.example.com", Status: "error", Detail: "the session ended",
		Hint: "run: bp auth workspace team.example.com",
	}, checks["session.team.example.com"])
	assert.Equal(t, "run: bp auth instance admin.example.com", checks["session.admin.example.com"].Hint)

	// A lost token says so too.
	sys.Keyring = &testhelpers.Keyring{}
	_, checks = remote(t, sys, env)
	assert.Equal(t, "its token is lost", checks["session.team.example.com"].Detail)
}

func TestServerProblems(t *testing.T) {
	t.Parallel()
	in, sys, env := signedIn(t)
	in.Version = "v2.0.0"
	code, checks := remote(t, sys, env)
	assert.Equal(t, exitcode.Failure, code)
	assert.Equal(t, "error", checks["server.api.example.com"].Status)
	assert.Contains(t, checks["server.api.example.com"].Detail, "BusyPeople v2.0.0, which doesn't match this bp")
	assert.Equal(t, "skipped", checks["session.team.example.com"].Status)

	// No network: the server is not reached, nothing else is asked.
	code, checks = remote(t, testhelpers.System{Keyring: sys.Keyring}, env)
	assert.Equal(t, exitcode.Failure, code)
	assert.Equal(t, "error", checks["server.api.example.com"].Status)
	assert.Contains(t, checks["server.api.example.com"].Detail, "not reached")
	assert.Equal(t, "skipped", checks["clock.api.example.com"].Status)
	assert.Equal(t, "skipped", checks["session.team.example.com"].Status)
}

func TestClockSkew(t *testing.T) {
	t.Parallel()
	in, sys, env := signedIn(t)
	in.SetClockSkew(5 * time.Minute)
	code, checks := remote(t, sys, env)
	assert.Equal(t, exitcode.OK, code, "a warning keeps the exit code")
	assert.Equal(t, "warning", checks["clock.api.example.com"].Status)
	assert.Equal(t, "this computer is 5m0s behind api.example.com", checks["clock.api.example.com"].Detail)

	in.SetClockSkew(-2 * time.Minute)
	_, checks = remote(t, sys, env)
	assert.Equal(t, "this computer is 2m0s ahead of api.example.com", checks["clock.api.example.com"].Detail)
}
