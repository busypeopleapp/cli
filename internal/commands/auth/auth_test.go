package auth_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"busypeople.tech/server/pkg/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/auth"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/testhelpers"
)

var commands = []app.CommandFunc{auth.Command}

// signedIn signs in to team.example.com through the fake browser, and
// returns what the next runs need.
func signedIn(t *testing.T) (*testhelpers.Instance, testhelpers.System, map[string]string, *testhelpers.Keyring) {
	t.Helper()
	in := testhelpers.NewInstance(t)
	keyring := &testhelpers.Keyring{}
	sys := testhelpers.System{Transport: in.Transport(), OpenURL: in.Browser(), Keyring: keyring}
	env := map[string]string{"BP_CONFIG_DIR": t.TempDir()}
	code, stdout, stderr := testhelpers.RunSystem(t, sys, env, commands,
		"--json", "auth", "workspace", "http://team.example.com", "--alias", "t")
	require.Equal(t, exitcode.OK, code, stderr)
	var ws session.Workspace
	require.NoError(t, json.Unmarshal([]byte(stdout), &ws))
	assert.Equal(t, "team.example.com", ws.Host)
	assert.Equal(t, testhelpers.TeamID, ws.ID)
	assert.Equal(t, "ada@example.com", ws.Email)
	assert.Contains(t, stderr, "Sign in to team.example.com in your browser")
	return in, sys, env, keyring
}

func TestSignIn(t *testing.T) {
	t.Parallel()
	in, sys, env, keyring := signedIn(t)
	token, ok := keyring.Secret(session.KeyringService, "team.example.com")
	require.True(t, ok)
	assert.Equal(t, []string{token}, in.Sessions())
	assert.Eventually(t, func() bool { return in.Authorized() == 1 }, 5*time.Second, 10*time.Millisecond,
		"the browser goes to /app/authorized")
	assert.NoDirExists(t, filepath.Join(env["BP_CONFIG_DIR"], "tokens"), "the keychain holds the token")

	code, stdout, _ := testhelpers.RunSystem(t, sys, env, commands, "--json", "auth", "list")
	require.Equal(t, exitcode.OK, code)
	var items []auth.Item
	require.NoError(t, json.Unmarshal([]byte(stdout), &items))
	require.Len(t, items, 1)
	assert.True(t, items[0].Current)
	assert.Equal(t, "t", items[0].Alias)

	code, stdout, _ = testhelpers.RunSystem(t, sys, env, commands, "auth", "token", "t")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, token+"\n", stdout)

	code, stdout, stderr := testhelpers.RunSystem(t, sys, env, commands, "--json", "auth", "status")
	require.Equal(t, exitcode.OK, code, stderr)
	var status auth.Status
	require.NoError(t, json.Unmarshal([]byte(stdout), &status))
	assert.Equal(t, api.Version, status.ServerVersion)
	assert.Equal(t, "password", status.Method)

	code, _, stderr = testhelpers.RunSystem(t, sys, env, commands, "-n", "auth", "refresh")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "Session of team.example.com refreshed")
	refreshed, _ := keyring.Secret(session.KeyringService, "team.example.com")
	assert.NotEqual(t, token, refreshed)
	assert.Equal(t, []string{refreshed}, in.Sessions())

	code, _, stderr = testhelpers.RunSystem(t, sys, env, commands, "-n", "auth", "logout")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "Signed out of team.example.com")
	assert.Empty(t, in.Sessions(), "the session ends on the server")
	_, ok = keyring.Secret(session.KeyringService, "team.example.com")
	assert.False(t, ok)

	code, _, stderr = testhelpers.RunSystem(t, sys, env, commands, "-n", "auth", "status")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Contains(t, stderr, "not signed in")
}

func TestSignInOutOfBand(t *testing.T) {
	t.Parallel()
	in := testhelpers.NewInstance(t)
	sys := testhelpers.System{Transport: in.Transport(), Stdin: in.Grant("team.example.com", "") + "\n"}
	env := map[string]string{"BP_CONFIG_DIR": t.TempDir()}
	code, _, stderr := testhelpers.RunSystem(
		t,
		sys,
		env,
		commands,
		"-n",
		"auth",
		"ws",
		"team.example.com",
		"--no-browser",
	)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "then type the code the page shows")
	assert.Contains(t, stderr, "https://team.example.com/app/authorize?")
	assert.Contains(t, stderr, "redirect_uri=urn%3Aietf%3Awg%3Aoauth%3A2.0%3Aoob")
	assert.Contains(t, stderr, "Signed in to Team (team.example.com) as ada@example.com")

	// No keychain: the token is in a file only its owner reads.
	assert.Contains(t, stderr, "No keychain here")
	path := filepath.Join(env["BP_CONFIG_DIR"], "tokens", "team.example.com")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, []string{string(data)}, in.Sessions())
	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(path)
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		info, statErr = os.Stat(filepath.Dir(path))
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	}

	sys.Stdin = ""
	code, _, stderr = testhelpers.RunSystem(
		t,
		sys,
		env,
		commands,
		"-n",
		"auth",
		"ws",
		"team.example.com",
		"--no-browser",
	)
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "no code given")
}

func TestSignInWrongCode(t *testing.T) {
	t.Parallel()
	in := testhelpers.NewInstance(t)
	sys := testhelpers.System{Transport: in.Transport(), Stdin: "WRONG\n"}
	env := map[string]string{"BP_CONFIG_DIR": t.TempDir()}
	code, _, stderr := testhelpers.RunSystem(
		t,
		sys,
		env,
		commands,
		"-n",
		"auth",
		"ws",
		"team.example.com",
		"--no-browser",
	)
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Contains(t, stderr, "the code is wrong or has expired")
	assert.NotContains(t, stderr, "the session of")
	assert.Empty(t, in.Sessions())
}

func TestBrokenKeyring(t *testing.T) {
	t.Parallel()
	in := testhelpers.NewInstance(t)
	sys := testhelpers.System{
		Transport: in.Transport(),
		OpenURL:   in.Browser(),
		Keyring:   &testhelpers.Keyring{Broken: true},
	}
	env := map[string]string{"BP_CONFIG_DIR": t.TempDir()}
	code, _, stderr := testhelpers.RunSystem(t, sys, env, commands, "-n", "auth", "ws", "http://team.example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.FileExists(t, filepath.Join(env["BP_CONFIG_DIR"], "tokens", "team.example.com"))

	code, stdout, _ := testhelpers.RunSystem(t, sys, env, commands, "auth", "token")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, []string{strings.TrimSpace(stdout)}, in.Sessions())
}

func TestSignInInstance(t *testing.T) {
	t.Parallel()
	in := testhelpers.NewInstance(t)
	in.InstanceAdmin = true
	sys := testhelpers.System{Transport: in.Transport(), OpenURL: in.Browser(), Keyring: &testhelpers.Keyring{}}
	env := map[string]string{"BP_CONFIG_DIR": t.TempDir()}
	// Any address of the instance leads to its administration host.
	code, stdout, stderr := testhelpers.RunSystem(
		t,
		sys,
		env,
		commands,
		"--json",
		"auth",
		"instance",
		"http://example.com",
	)
	require.Equal(t, exitcode.OK, code, stderr)
	var ws session.Workspace
	require.NoError(t, json.Unmarshal([]byte(stdout), &ws))
	assert.Equal(t, "admin.example.com", ws.Host)
	assert.True(t, ws.Admin)
	assert.True(t, ws.InstanceAdmin)
	assert.Empty(t, ws.ID)

	code, stdout, _ = testhelpers.RunSystem(t, sys, env, commands, "--json", "auth", "list")
	require.Equal(t, exitcode.OK, code)
	var items []auth.Item
	require.NoError(t, json.Unmarshal([]byte(stdout), &items))
	require.Len(t, items, 1)
	assert.False(t, items[0].Current, "an instance session never becomes the current workspace")

	code, _, stderr = testhelpers.RunSystem(t, sys, env, commands, "auth", "status", "admin.example.com")
	require.Equal(t, exitcode.OK, code, stderr)

	code, _, stderr = testhelpers.RunSystem(t, sys, env, commands, "auth", "use", "admin.example.com")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "administration of an instance")
}

func TestErrors(t *testing.T) {
	t.Parallel()
	in, sys, env, _ := signedIn(t)
	for _, c := range []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"unknown workspace", []string{"auth", "status", "nope"}, exitcode.NotFound, "no workspace nope"},
		{"no such workspace", []string{"auth", "ws", "http://nope.example.com"}, exitcode.NotFound, "no workspace at nope.example.com"},
		{"admin host", []string{"auth", "ws", "http://admin.example.com"}, exitcode.Usage, "use bp auth instance"},
		{"app domain", []string{"auth", "ws", "http://example.com"}, exitcode.Usage, "not a workspace's address"},
		{"not an address", []string{"auth", "ws", "ftp://team.example.com"}, exitcode.Usage, "is not an address"},
		{"alias taken", []string{"auth", "ws", "http://other.example.com", "--alias", "t"}, exitcode.Usage, "taken by team.example.com"},
	} {
		code, _, stderr := testhelpers.RunSystem(t, sys, env, commands, append([]string{"-n"}, c.args...)...)
		assert.Equal(t, c.code, code, c.name)
		assert.Contains(t, stderr, c.stderr, c.name)
	}

	in.Version = "v1.2.0"
	code, _, stderr := testhelpers.RunSystem(t, sys, env, commands, "-n", "auth", "status")
	assert.Equal(t, exitcode.ServerTooOld, code)
	assert.Contains(t, stderr, "BusyPeople v1.2.0")

	in.Version = api.Version
	in.EndSessions()
	code, _, stderr = testhelpers.RunSystem(t, sys, env, commands, "-n", "auth", "status")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Contains(t, stderr, "sign in again with bp auth workspace team.example.com")
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	_, sys, env, _ := signedIn(t)
	for _, args := range [][]string{
		{"auth", "use", "--generate-shell-completion"},
		{"auth", "status", "-w", "--generate-shell-completion"},
	} {
		code, stdout, _ := testhelpers.RunSystem(t, sys, env, commands, args...)
		require.Equal(t, exitcode.OK, code)
		assert.Contains(t, stdout, "team.example.com:Team\n", args)
		assert.Contains(t, stdout, "t:team.example.com\n", args)
	}
}
