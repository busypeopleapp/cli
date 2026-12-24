package session_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/session"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestParseAddress(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]session.Address{
		"team.example.com":               {"https://team.example.com", "team.example.com", "team.example.com"},
		"https://Team.Example.com/x/y?z": {"https://team.example.com", "team.example.com", "team.example.com"},
		"http://localhost:8080":          {"http://localhost:8080", "localhost:8080", "localhost"},
		"  team.example.com  ":           {"https://team.example.com", "team.example.com", "team.example.com"},
		"https://team.example.com:8443/": {"https://team.example.com:8443", "team.example.com:8443", "team.example.com"},
	} {
		got, err := session.ParseAddress(raw)
		require.NoError(t, err, raw)
		assert.Equal(t, want, got, raw)
	}
	for _, raw := range []string{"", "ftp://team.example.com", "https://", "https://ada:secret@team.example.com"} {
		_, err := session.ParseAddress(raw)
		assert.ErrorIs(t, err, session.ErrInvalidAddress, raw)
	}
}

func TestDiscoverySlug(t *testing.T) {
	t.Parallel()
	d := session.Discovery{AppDomain: "example.com"}
	slug, ok := d.Slug("team.example.com")
	assert.True(t, ok)
	assert.Equal(t, "team", slug)
	for _, host := range []string{"example.com", "admin.example.com", "a.b.example.com", "team.example.org"} {
		_, ok = d.Slug(host)
		assert.False(t, ok, host)
	}
	assert.Equal(t, "admin.example.com", d.AdminHostname())
}

func TestWorkspaces(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	list, err := session.LoadWorkspaces(dir)
	require.NoError(t, err)
	_, err = list.Find("")
	require.ErrorIs(t, err, session.ErrUnknownWorkspace)

	list.Put(session.Workspace{Host: "team.example.com", ID: "id-1", Slug: "team", Alias: "t"})
	list.Put(session.Workspace{Host: "team.example.org", ID: "id-2", Slug: "team"})
	list.Put(session.Workspace{Host: "admin.example.com", Admin: true})
	list.Put(session.Workspace{Host: "team.example.com", ID: "id-1", Slug: "team", Name: "Team"})
	list.Current = "team.example.org"
	require.NoError(t, list.Save(dir))
	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(filepath.Join(dir, "workspaces.toml"))
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	list, err = session.LoadWorkspaces(dir)
	require.NoError(t, err)
	require.Len(t, list.List, 3)
	for ref, host := range map[string]string{
		"":                         "team.example.org",
		"t":                        "team.example.com",
		"TEAM.example.com":         "team.example.com",
		"https://team.example.org": "team.example.org",
		"id-2":                     "team.example.org",
		"admin.example.com":        "admin.example.com",
	} {
		ws, findErr := list.Find(ref)
		require.NoError(t, findErr, ref)
		assert.Equal(t, host, ws.Host, ref)
	}
	ws, _ := list.Find("t")
	assert.Equal(t, "Team", ws.Name, "Put replaces")
	assert.Equal(t, "t", ws.Alias, "Put keeps the alias")
	_, err = list.Find("team")
	require.ErrorIs(t, err, session.ErrAmbiguousWorkspace)
	_, err = list.Find("nope")
	require.ErrorIs(t, err, session.ErrUnknownWorkspace)

	list.Remove("team.example.org")
	assert.Equal(t, "team.example.com", list.Current, "the first workspace left becomes current")
	list.Remove("team.example.com")
	assert.Empty(t, list.Current, "never an admin session")
}

func TestTokens(t *testing.T) {
	t.Parallel()
	keyring := &testhelpers.Keyring{}
	tokens := session.Tokens{Dir: t.TempDir(), Keyring: keyring}
	_, err := tokens.Get("team.example.com")
	require.ErrorIs(t, err, session.ErrNoToken)

	// Without a working keychain, a file; with one, the keychain, and the
	// file goes.
	keyring.Broken = true
	inKeychain, err := tokens.Set("localhost:8080", "one")
	require.NoError(t, err)
	assert.False(t, inKeychain)
	assert.FileExists(t, filepath.Join(tokens.Dir, "tokens", "localhost_8080"))
	keyring.Broken = false
	inKeychain, err = tokens.Set("localhost:8080", "two")
	require.NoError(t, err)
	assert.True(t, inKeychain)
	assert.NoFileExists(t, filepath.Join(tokens.Dir, "tokens", "localhost_8080"))
	token, err := tokens.Get("localhost:8080")
	require.NoError(t, err)
	assert.Equal(t, "two", token)

	require.NoError(t, tokens.Delete("localhost:8080"))
	_, err = tokens.Get("localhost:8080")
	require.ErrorIs(t, err, session.ErrNoToken)
}
