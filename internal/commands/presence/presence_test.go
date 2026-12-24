package presence_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/presence"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const samID = "0199b000-0000-7000-8000-000000000602"

// signedIn is bp on a workspace where Bob is online, Sam doesn't want to
// be disturbed and the others are not there.
func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, presence.Command)
	f.Env["TZ"] = "UTC"
	f.Instance.Handle("GET /realtime/presence", func(w http.ResponseWriter, r *http.Request) {
		list := []any{}
		for _, id := range r.URL.Query()["user"] {
			p := map[string]any{"user": id, "status": "offline", "last_seen": "2026-12-20T10:00:00Z"}
			switch id {
			case testhelpers.BobID:
				p = map[string]any{"user": id, "status": "online", "last_seen": nil}
			case samID:
				p = map[string]any{"user": id, "status": "dnd", "last_seen": nil}
			}
			list = append(list, p)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"list": list})
	})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"user_id": testhelpers.UserID, "email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
		},
	}})
	return f
}

func TestGet(t *testing.T) {
	t.Parallel()
	f := signedIn(t)

	code, stdout, stderr := f.Run(t, "presence", "get")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "online")
	assert.Less(t, strings.Index(stdout, "Bob Martin"), strings.Index(stdout, "Sam"), "by status")
	assert.NotContains(t, stdout, "Ada", "not there")

	code, stdout, stderr = f.Run(t, "--json", "presence", "get", "bob@example.com", "me")
	require.Equal(t, exitcode.OK, code, stderr)
	var list []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &list), stdout)
	require.Len(t, list, 2)
	assert.Equal(t, "online", list[0]["status"])
	assert.Equal(t, "Ada Lovelace", list[1]["name"])
	assert.Equal(t, "offline", list[1]["status"])

	code, _, stderr = f.Run(t, "presence", "get", "nobody@example.com")
	assert.Equal(t, exitcode.NotFound, code, stderr)
}

func TestSet(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PUT /realtime/presence", http.StatusNoContent, nil)

	code, _, stderr := f.Run(t, "presence", "set", "dnd")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "status set: dnd")
	calls := f.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, map[string]any{"status": "dnd"}, calls[0].Body)

	for _, args := range [][]string{{}, {"busy"}, {"offline"}, {"away", "dnd"}} {
		code, _, _ = f.Run(t, append([]string{"presence", "set"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
	assert.Len(t, f.Calls(), 1)

	_, stdout, _ := f.Run(t, "presence", "set", "--generate-shell-completion")
	for _, status := range []string{"online", "away", "dnd"} {
		assert.Contains(t, stdout, status)
	}
}
