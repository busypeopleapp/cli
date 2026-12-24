package workspace_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/workspace"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

// signedIn is bp on a workspace whose settings are those returned, changed
// as the server does.
func signedIn(t *testing.T) (*testhelpers.SignedIn, map[string]string) {
	t.Helper()
	f := testhelpers.SignIn(t, workspace.Command)
	settings := map[string]string{
		"chats.private.enabled": "true", "chats.private.recovery_enabled": "true",
		"chats.private.master_password_min_entropy_bits": "75", "chats.group.max_members": "50",
	}
	write := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	answer := func(w http.ResponseWriter) {
		list := []any{}
		for key, value := range settings {
			list = append(list, map[string]any{"key": key, "value": value})
		}
		write(w, http.StatusOK, map[string]any{"categories": []any{}, "list": list})
	}
	f.Instance.Handle("GET /workspaces/settings", func(w http.ResponseWriter, _ *http.Request) { answer(w) })
	f.Instance.Handle("PATCH /workspaces/settings", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Settings map[string]string `json:"settings"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Settings["chats.private.master_password_min_entropy_bits"] == "500" {
			write(w, http.StatusForbidden, map[string]any{"type": "Forbidden", "message": "admins only"})
			return
		}
		maps.Copy(settings, in.Settings)
		answer(w)
	})
	return f, settings
}

func TestEncryptionGet(t *testing.T) {
	t.Parallel()
	f, _ := signedIn(t)
	code, stdout, stderr := f.Run(t, "wsp", "enc", "get")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "75 bits at least")
	code, stdout, stderr = f.Run(t, "--json", "workspace", "encryption", "get")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.JSONEq(t,
		`{"private_chats": true, "recovery": true, "master_password_min_entropy_bits": 75}`, stdout)
}

func TestEncryptionSet(t *testing.T) {
	t.Parallel()
	f, settings := signedIn(t)
	before := maps.Clone(settings)
	set := func(code int, args ...string) string {
		got, _, stderr := f.Run(t, append([]string{"wsp", "encryption", "set"}, args...)...)
		require.Equal(t, code, got, stderr)
		return stderr
	}
	assert.Contains(t, set(exitcode.Usage), "nothing to change")
	assert.Contains(t, set(exitcode.Usage, "--recovery", "maybe"), "on, off")
	assert.Contains(t, set(exitcode.Usage, "--min-entropy", "strong"), "not a number of bits")
	set(exitcode.Usage, "--min-entropy", "0")
	set(exitcode.Usage, "off")
	set(exitcode.Usage, "--private-chats", "off") // Needs --yes.
	assert.Contains(t, set(exitcode.Forbidden, "--min-entropy", "500"), "admins only")
	assert.Equal(t, before, settings, "nothing changed")

	set(exitcode.OK, "--recovery", "off", "--min-entropy", "90")
	assert.Equal(t, "false", settings["chats.private.recovery_enabled"])
	assert.Equal(t, "90", settings["chats.private.master_password_min_entropy_bits"])
	assert.Equal(t, "true", settings["chats.private.enabled"], "not given, not changed")

	code, stdout, stderr := f.Run(t, "--yes", "--json", "wsp", "encryption", "set", "--private-chats", "off")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.JSONEq(t,
		`{"private_chats": false, "recovery": false, "master_password_min_entropy_bits": 90}`, stdout)
	set(exitcode.OK, "--private-chats", "on")
	assert.Equal(t, "true", settings["chats.private.enabled"])
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f, _ := signedIn(t)
	code, stdout, _ := f.Run(t, "wsp", "encryption", "set", "--recovery", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "off")
}
