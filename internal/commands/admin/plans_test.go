package admin_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

// plans runs bp admin plans, which must end with code, and returns its
// stdout and its messages.
func plans(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) (string, string) {
	t.Helper()
	got, stdout, stderr := f.Run(t, append([]string{"adm", "plans"}, args...)...)
	require.Equal(t, code, got, "%v: %s", args, stderr)
	return stdout, stderr
}

func TestPlans(t *testing.T) {
	t.Parallel()
	f := instance(t)
	stdout, _ := plans(t, f, exitcode.OK, "ls", "pr", "o")
	assert.Contains(t, stdout, "Pro\t1\t50\t10.0 GB\tunlimited\t0\tunlimited", "0 is a limit")
	calls := f.Calls()
	assert.Equal(t, "name=pr%20o&order=name", calls[len(calls)-1].Query)

	for _, ref := range []string{"Pro", "pro", planID} {
		stdout, _ = plans(t, f, exitcode.OK, "show", ref)
		for _, want := range []string{
			"Description: For teams", "People in a call: 8", "Files in a message: 5", "Months to sync: unlimited",
			"Features: Chats",
		} {
			assert.Contains(t, stdout, want, ref)
		}
		assert.NotContains(t, stdout, "Guests")
	}
	stdout, _ = plans(t, f, exitcode.OK, "show", "Team plan")
	assert.Contains(t, stdout, "outside the instance")
	assert.Contains(t, stdout, "Features: none")
	plans(t, f, exitcode.NotFound, "show", "Huge")
	plans(t, f, exitcode.Usage, "show")

	stdout, _ = plans(t, f, exitcode.OK, "features")
	assert.Contains(t, stdout, "guests\tGuests\tPeople from outside")
	stdout, _ = plans(t, f, exitcode.OK, "limits")
	assert.Contains(t, stdout, "sync_months\tMonths to sync")
	plans(t, f, exitcode.Usage, "limits", "Pro")
}

func TestPlanCreate(t *testing.T) {
	t.Parallel()
	f := instance(t)
	made := proPlan()
	made["name"], made["features"] = "Big team", []string{}
	f.Answer("POST /plans", 201, made)
	_, said := plans(t, f, exitcode.OK, "create", "Big team")
	assert.Contains(t, said, "bp adm ws update <workspace> --plan 'Big team'")
	assert.Contains(t, said, "It includes no feature: add some with bp adm plans update 'Big team' --add-feature")
	plans(t, f, exitcode.OK, "add", "Big team", "--users", "50", "--storage", "1.5 GB", "--messages", "unlimited",
		"--call-participants", "8", "--feature", "all", "--limit", "message_files=5,sync_months=unlimited")
	file := filepath.Join(t.TempDir(), "plan.jsonc")
	require.NoError(t, os.WriteFile(file, []byte(`{
		// What bp adm plans show --json writes.
		"id": "`+planID+`", "managed": false, "workspaces": 3, "created_at": "2026-12-01T10:00:00Z",
		"updated_at": "2026-12-01T10:00:00Z", "name": "Pro", "users": 10, "projects": null,
		"features": ["guests"], "limits": {"sync_months": 3},
	}`), 0o600))
	plans(t, f, exitcode.OK, "create", "Copy", "--file", file, "--users", "20")
	f.Sys.Stdin = `{"name": "Piped"}`
	plans(t, f, exitcode.OK, "create", "--file", "-", "--feature", "chats")
	got := sent(f, http.MethodPost)
	require.Len(t, got, 4)
	assert.JSONEq(t, `{"name":"Big team"}`, got[0])
	assert.JSONEq(t, `{"name":"Big team","users":50,"storage":1610612736,"messages":null,"call_participants":8,
		"features":["chats","guests"],"limits":{"message_files":5}}`, got[1])
	assert.JSONEq(t, `{"name":"Copy","users":20,"projects":null,"features":["guests"],"limits":{"sync_months":3}}`,
		got[2], "the flags go over the file")
	assert.JSONEq(t, `{"name":"Piped","features":["chats"]}`, got[3])

	for _, args := range [][]string{
		{"create"},
		{"create", ""},
		{"create", "One", "Two"},
		{"create", "Pro", "--users", "many"},
		{"create", "Pro", "--users", "-3"},
		{"create", "Pro", "--users", "3000000000"},
		{"create", "Pro", "--storage", "10 apples"},
		{"create", "Pro", "--call-participants", "1"},
		{"create", "Pro", "--limit", "message_files"},
		{"create", "Pro", "--limit", "message_files=few"},
		{"create", "Pro", "--limit", "magic=3"},
		{"create", "Pro", "--feature", "magic"},
		{"create", "Pro", "--file", filepath.Join(t.TempDir(), "none")},
	} {
		plans(t, f, exitcode.Usage, args...)
	}
	for _, body := range []string{"", "[]", "{", `{"users": 3}`, `{"name": "Pro", "seats": 3}`, `{"name": 3}`} {
		f.Sys.Stdin = body
		plans(t, f, exitcode.Usage, "create", "--file", "-")
	}
	assert.Len(t, sent(f, http.MethodPost), 4)
}

func TestPlanUpdate(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("PATCH /plans/{id}", 200, proPlan())
	_, said := plans(
		t,
		f,
		exitcode.OK,
		"update",
		"Pro",
		"--name",
		"Plus",
		"--description",
		"",
		"--users",
		"unlimited",
		"--storage",
		"10GB",
		"--limit",
		"message_files=unlimited",
		"--limit",
		"sync_months=6",
		"--add-feature",
		"guests",
	)
	assert.Contains(t, said, "Pro changed")
	plans(t, f, exitcode.OK, "edit", "Pro", "--add-feature", "all", "--remove-feature", "chats")
	plans(t, f, exitcode.OK, "update", "Pro", "--remove-feature", "all")
	f.Sys.Stdin = `{"name": "Pro", "users": null, "messages": 100, "features": ["guests"], "limits": {"message_files": null}}`
	plans(t, f, exitcode.OK, "update", "Pro", "--file", "-", "--add-feature", "chats")
	got := sent(f, http.MethodPatch)
	require.Len(t, got, 4)
	assert.JSONEq(t, `{"name":"Plus","description":"","users":-1,"features":["chats","guests"],
		"limits":{"message_files":-1,"sync_months":6}}`, got[0], "what is the same isn't sent")
	assert.JSONEq(t, `{"features":["guests"]}`, got[1])
	assert.JSONEq(t, `{"features":[]}`, got[2])
	assert.JSONEq(t, `{"users":-1,"messages":100,"features":["guests","chats"],"limits":{"message_files":-1}}`, got[3])

	// What show writes changes nothing.
	stdout, _ := plans(t, f, exitcode.OK, "show", "Pro", "--json")
	require.True(t, json.Valid([]byte(stdout)))
	f.Sys.Stdin = stdout
	_, said = plans(t, f, exitcode.OK, "update", "Pro", "--file", "-")
	assert.Contains(t, said, "nothing changed")

	plans(t, f, exitcode.Usage, "update", "Pro")
	plans(t, f, exitcode.Usage, "update", "Pro", "--name", "")
	plans(t, f, exitcode.Usage, "update", "--users", "3")
	plans(t, f, exitcode.NotFound, "update", "Huge", "--users", "3")
	plans(t, f, exitcode.Forbidden, "update", "Team plan", "--users", "3")
	assert.Len(t, sent(f, http.MethodPatch), 4)
}

func TestPlanDelete(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("DELETE /plans/{id}", 204, nil)
	plans(t, f, exitcode.Usage, "rm", "Pro")
	plans(t, f, exitcode.Usage, "rm", "--yes")
	plans(t, f, exitcode.Forbidden, "rm", "Pro", "Team plan", "--yes")
	assert.Empty(t, changes(f))
	_, said := plans(t, f, exitcode.OK, "delete", "Pro", "--yes")
	assert.Contains(t, said, "plan Pro deleted")
	assert.Equal(t, []string{"DELETE /plans/" + planID}, changes(f))
}

func TestPlanCompletion(t *testing.T) {
	t.Parallel()
	f := instance(t)
	for want, args := range map[string][]string{
		"Pro":           {"show"},
		"Team":          {"rm"},
		"all":           {"create", "New", "--feature"},
		"guests:Guests": {"update", "Pro", "--add-feature"},
		"sync_months=":  {"create", "New", "--limit"},
		"unlimited":     {"create", "New", "--users"},
	} {
		stdout, _ := plans(t, f, exitcode.OK, append(args, "--generate-shell-completion")...)
		assert.Contains(t, stdout, want, args)
	}
}
