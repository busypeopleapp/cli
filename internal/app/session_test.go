package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/auth"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/testhelpers"
)

// probe is a command that uses the session as every command does, and
// calls the API with it.
func probe(st *app.State) *cli.Command {
	return &cli.Command{
		Name: "probe",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			ws, c, err := st.Session(ctx, cmd.Args().First())
			if err != nil {
				return err
			}
			if _, err = c.SessionsGetWithResponse(ctx); err != nil {
				return st.APIError(ws, err)
			}
			return st.Printer.Value(ws.Host, ws.Host)
		},
	}
}

var sessionCommands = []app.CommandFunc{auth.Command, probe}

func signIn(t *testing.T) (*testhelpers.Instance, testhelpers.System, map[string]string, *testhelpers.Keyring) {
	t.Helper()
	in := testhelpers.NewInstance(t)
	keyring := &testhelpers.Keyring{}
	sys := testhelpers.System{Transport: in.Transport(), OpenURL: in.Browser(), Keyring: keyring}
	env := map[string]string{"BP_CONFIG_DIR": t.TempDir()}
	code, _, stderr := testhelpers.RunSystem(
		t,
		sys,
		env,
		sessionCommands,
		"-n",
		"auth",
		"ws",
		"http://team.example.com",
	)
	require.Equal(t, exitcode.OK, code, stderr)
	return in, sys, env, keyring
}

// age sets when the session of team.example.com was last refreshed, and
// when it ends.
func age(t *testing.T, dir string, refreshed, expires time.Time) {
	t.Helper()
	list, err := session.LoadWorkspaces(dir)
	require.NoError(t, err)
	ws, err := list.Find("team.example.com")
	require.NoError(t, err)
	ws.Refreshed, ws.Expires = refreshed, expires
	require.NoError(t, list.Save(dir))
}

func TestSessionRefresh(t *testing.T) {
	t.Parallel()
	in, sys, env, keyring := signIn(t)
	token, _ := keyring.Secret(session.KeyringService, "team.example.com")

	// Refreshed less than a day ago: used as it is.
	code, stdout, stderr := testhelpers.RunSystem(t, sys, env, sessionCommands, "probe")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "team.example.com\n", stdout)
	same, _ := keyring.Secret(session.KeyringService, "team.example.com")
	assert.Equal(t, token, same)

	// A day old: refreshed first, and the command goes on with the new
	// token.
	old := time.Now().Add(-25 * time.Hour)
	age(t, env["BP_CONFIG_DIR"], old, time.Now().Add(29*24*time.Hour))
	code, _, stderr = testhelpers.RunSystem(t, sys, env, sessionCommands, "probe")
	require.Equal(t, exitcode.OK, code, stderr)
	refreshed, _ := keyring.Secret(session.KeyringService, "team.example.com")
	assert.NotEqual(t, token, refreshed)
	assert.Equal(t, []string{refreshed}, in.Sessions())
	list, err := session.LoadWorkspaces(env["BP_CONFIG_DIR"])
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), list.List[0].Refreshed, time.Minute)

	// Ended on the server: sign in again.
	age(t, env["BP_CONFIG_DIR"], old, time.Now().Add(29*24*time.Hour))
	in.EndSessions()
	code, _, stderr = testhelpers.RunSystem(t, sys, env, sessionCommands, "probe")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Contains(t, stderr, "sign in again with bp auth workspace team.example.com")
}

func TestSessionExpired(t *testing.T) {
	t.Parallel()
	_, sys, env, _ := signIn(t)
	age(t, env["BP_CONFIG_DIR"], time.Now().Add(-40*24*time.Hour), time.Now().Add(-time.Hour))
	code, _, stderr := testhelpers.RunSystem(t, sys, env, sessionCommands, "probe")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Contains(t, stderr, "sign in again")
}

func TestSessionToken(t *testing.T) {
	t.Parallel()
	in, sys, env, keyring := signIn(t)
	token, _ := keyring.Secret(session.KeyringService, "team.example.com")

	// A script, on a machine that never signed in: BP_TOKEN and the
	// workspace's address, and nothing is written.
	ci := map[string]string{"BP_CONFIG_DIR": t.TempDir(), "BP_TOKEN": token, "BP_WORKSPACE": "http://team.example.com"}
	sys.Keyring = &testhelpers.Keyring{}
	code, stdout, stderr := testhelpers.RunSystem(t, sys, ci, sessionCommands, "probe")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "team.example.com\n", stdout)
	assert.NoFileExists(t, ci["BP_CONFIG_DIR"]+"/workspaces.toml")

	code, stdout, stderr = testhelpers.RunSystem(t, sys, ci, sessionCommands, "--json", "auth", "status")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, `"email": "ada@example.com"`)

	// On a workspace signed in to, BP_TOKEN wins over the stored token,
	// which is never refreshed with it.
	env["BP_TOKEN"] = "not-a-session"
	age(t, env["BP_CONFIG_DIR"], time.Now().Add(-25*time.Hour), time.Now().Add(29*24*time.Hour))
	sys.Keyring = keyring
	code, _, stderr = testhelpers.RunSystem(t, sys, env, sessionCommands, "probe")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Contains(t, stderr, "the session of BP_TOKEN ended")
	assert.Equal(t, []string{token}, in.Sessions())

	delete(ci, "BP_WORKSPACE")
	code, _, stderr = testhelpers.RunSystem(t, sys, ci, sessionCommands, "probe")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "BP_TOKEN needs the workspace's address")
}
