package admin_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

func aProvider(id, name string, enabled, configured bool) object {
	return object{
		"provider": id, "name": name, "enabled": enabled, "configured": configured,
		"callback_url": "https://api.example.com/auth/" + id + "/callback",
	}
}

// withProviders is instance with Google on, GitHub ready, and Apple
// without credentials.
func withProviders(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := instance(t)
	f.Answer("GET /auth/providers", 200, object{"list": []object{
		aProvider("google", "Google", true, true), aProvider("github", "GitHub", false, true),
		aProvider("apple", "Apple", false, false),
	}})
	for _, key := range []string{
		"auth.methods.google", "auth.methods.github", "auth.google.client_id", "auth.apple.client_id",
		"auth.apple.team_id", "auth.apple.key_id",
	} {
		f.Answer("GET /settings/"+key, 200, setting(key, "string", "before", "", nil))
	}
	for _, key := range []string{"auth.google.client_secret", "auth.apple.private_key"} {
		f.Answer("GET /settings/"+key, 200, setting(key, "string", "**************", "", object{"sensitive": true}))
	}
	f.Answer("PATCH /settings/{key}", 200, object{"key": "auth"})
	return f
}

// providers runs bp admin providers, which must end with code, and returns
// its stdout and its messages.
func providers(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) (string, string) {
	t.Helper()
	got, stdout, stderr := f.Run(t, append([]string{"adm", "providers"}, args...)...)
	require.Equal(t, code, got, "%v: %s", args, stderr)
	assert.NotContains(t, stderr, "s3cret")
	return stdout, stderr
}

func TestProviders(t *testing.T) {
	t.Parallel()
	f := withProviders(t)
	stdout, _ := providers(t, f, exitcode.OK, "ls")
	assert.Contains(t, stdout, "google\ton\tset\thttps://api.example.com/auth/google/callback\n")
	assert.Contains(t, stdout, "github\toff\tset\t")
	assert.Contains(t, stdout, "apple\toff\tnone\t")
	providers(t, f, exitcode.Usage, "ls", "google")
	stdout, _ = providers(t, f, exitcode.OK, "on", "--generate-shell-completion")
	assert.Contains(t, stdout, "github:GitHub")
}

func TestProviderSwitch(t *testing.T) {
	t.Parallel()
	f := withProviders(t)
	_, said := providers(t, f, exitcode.OK, "on", "GitHub")
	assert.Contains(t, said, "GitHub is on")
	providers(t, f, exitcode.OK, "on", "google")
	_, said = providers(t, f, exitcode.Conflict, "on", "apple")
	assert.Contains(t, said, "bp adm providers set apple")
	providers(t, f, exitcode.Usage, "off", "google")
	providers(t, f, exitcode.NotFound, "off", "myspace")
	providers(t, f, exitcode.Usage, "off")
	assert.Equal(t, []string{"PATCH /settings/auth.methods.github"}, changes(f), "google is on already")
	providers(t, f, exitcode.OK, "off", "google", "--yes")
	assert.Equal(t, []string{`{"value":"true"}`, `{"value":"false"}`}, trimmed(sent(f, http.MethodPatch)))
}

func TestProviderSet(t *testing.T) {
	t.Parallel()
	f := withProviders(t)
	f.Sys.Stdin = "s3cret\n"
	_, said := providers(t, f, exitcode.OK, "set", "google", "--client-id", "id", "--stdin")
	assert.Contains(t, said, "https://api.example.com/auth/google/callback")
	f.Sys.Stdin = "-----BEGIN s3cret-----\nkey\n"
	_, said = providers(
		t,
		f,
		exitcode.OK,
		"set",
		"apple",
		"--client-id",
		"id",
		"--team-id",
		"T",
		"--key-id",
		"K",
		"--stdin",
	)
	assert.Contains(t, said, "still missing")
	assert.Equal(t, []string{
		"PATCH /settings/auth.google.client_id", "PATCH /settings/auth.google.client_secret",
		"PATCH /settings/auth.apple.client_id", "PATCH /settings/auth.apple.key_id",
		"PATCH /settings/auth.apple.private_key", "PATCH /settings/auth.apple.team_id",
	}, changes(f))
	got := sent(f, http.MethodPatch)
	assert.JSONEq(t, `{"value":"s3cret"}`, got[1])
	assert.JSONEq(t, `{"value":"-----BEGIN s3cret-----\nkey"}`, got[4])

	providers(t, f, exitcode.Usage, "set", "google")
	providers(t, f, exitcode.Usage, "set", "google", "--team-id", "T")
	f.Sys.Stdin = ""
	providers(t, f, exitcode.Usage, "set", "google", "--client-id", "id", "--stdin")
	providers(t, f, exitcode.NotFound, "set", "myspace", "--client-id", "id")
	assert.Len(t, changes(f), 6)
}

// trimmed are bodies without the newlines that end them.
func trimmed(bodies []string) []string {
	for i, b := range bodies {
		bodies[i] = strings.TrimSpace(b)
	}
	return bodies
}
