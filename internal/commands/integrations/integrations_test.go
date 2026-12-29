package integrations_test

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/integrations"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	acmeID  = "0199a000-0000-7000-8000-00000000b001"
	buildID = "0199a000-0000-7000-8000-00000000b002"
	adaID   = "0199a000-0000-7000-8000-00000000b003"
	eventID = "0199a000-0000-7000-8000-00000000b004"

	manifest = "https://acme.example.org/manifest.json"
	// flag asks for the completion of what precedes it.
	flag = "--generate-shell-completion"

	setupURL    = "https://acme.example.org/setup?code=once"
	settingsURL = "https://acme.example.org/settings?code=once"
)

type object = map[string]any

func TestList(t *testing.T) {
	t.Parallel()
	f, _ := workspace(t)
	stdout := ok(t, f, "ls")
	assert.Contains(t, stdout, acmeID+"\tAcme CI\t@acme\tupdate to approve\t2026-12-01\tBuilds things")
	assert.Contains(t, stdout, buildID+"\tBuild Bot\t@build\twebhook paused")
	fails(t, f, exitcode.Usage, "ls", "acme")
}

func TestShow(t *testing.T) {
	t.Parallel()
	f, _ := workspace(t)
	stdout := ok(t, f, "show", "@acme")
	for _, want := range []string{
		"Acme CI", "tasks:read: Read the tasks", "task.created", "Acme (hi@acme.example.org)", "Ada Lovelace",
		"tasks:write: Change the tasks", "project management", manifest, "https://acme.example.org/settings",
	} {
		assert.Contains(t, stdout, want)
	}
	stdout = ok(t, f, "show", "build bot")
	assert.Contains(t, stdout, "paused since")
	assert.Contains(t, stdout, "3 events waiting, 1 event dropped in 7 days")
	fails(t, f, exitcode.Usage, "show")
	fails(t, f, exitcode.NotFound, "show", "nothing")
}

func TestPreview(t *testing.T) {
	t.Parallel()
	f, _ := workspace(t)
	stdout := ok(t, f, "preview", manifest)
	for _, want := range []string{"Acme CI", "tasks:read: Read the tasks", "task.created", "sha-1"} {
		assert.Contains(t, stdout, want)
	}
	for _, wrong := range []string{"http://acme.example.org/m.json", "acme", "https://"} {
		fails(t, f, exitcode.Usage, "preview", wrong)
	}
	fails(t, f, exitcode.Usage, "preview")
}

func TestPreviewRefused(t *testing.T) {
	t.Parallel()
	f, _ := workspace(t)
	f.Answer("POST api.example.com/integrations/preview", 422, object{
		"type": "InvalidManifest", "message": "wrong manifest", "details": []string{"name is missing", "no scopes"},
	})
	code, _, stderr := f.Run(t, "int", "preview", manifest)
	assert.Equal(t, exitcode.ForStatus(422), code)
	assert.Contains(t, stderr, "wrong manifest")
	assert.Contains(t, stderr, "- name is missing\n- no scopes")
}

func TestAdd(t *testing.T) {
	t.Parallel()
	f, opened := workspace(t)
	added := acme()
	f.Answer("POST /integrations", 201, object{"integration": added, "setup_redirect": setupURL})

	fails(t, f, exitcode.Usage, "add", manifest)
	fails(t, f, exitcode.Conflict, "add", manifest, "--digest", "sha-0", "--yes")
	assert.Empty(t, sent(f, "/integrations"), "nothing added before the answer")

	assert.Contains(t, says(t, f, "add", manifest, "--digest", "sha-1", "--yes"),
		"Acme CI added: finish its setup in the browser")
	assert.JSONEq(t, `{"manifest_url":"`+manifest+`","manifest_digest":"sha-1"}`, sent(f, "/integrations")[0])
	assert.Equal(t, []string{setupURL}, *opened)

	assert.Equal(t, setupURL, strings.TrimSpace(ok(t, f, "add", manifest, "--no-browser", "--yes")))
	assert.Len(t, *opened, 1)
}

func TestSetup(t *testing.T) {
	t.Parallel()
	f, opened := workspace(t)
	f.Answer("POST /integrations/{id}/setup", 200, object{"setup_redirect": setupURL})
	f.Answer("POST /integrations/{id}/secret", 200, object{"setup_redirect": "file:///etc/passwd"})
	assert.Contains(t, says(t, f, "setup", "acme"), "finish its setup in the browser")
	assert.Equal(t, []string{setupURL}, *opened)

	fails(t, f, exitcode.Usage, "secret", "rotate", "acme")
	code, stdout, stderr := f.Run(t, "int", "secret", "rotate", "acme", "--yes")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "not a web page")
	assert.Contains(t, stdout, "file:///etc/passwd")
	assert.Len(t, *opened, 1, "only web pages open")

	f.Sys.OpenURL = func(string) error { return errors.New("no display") }
	code, stdout, stderr = f.Run(t, "int", "setup", "acme")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "no display")
	assert.Equal(t, setupURL, strings.TrimSpace(stdout))
}

func TestSettings(t *testing.T) {
	t.Parallel()
	f, opened := workspace(t)
	f.Answer("POST /integrations/"+acmeID+"/settings", 200, object{"settings_redirect": settingsURL})

	assert.Contains(t, says(t, f, "settings", "acme"), "the settings of Acme CI are open in the browser")
	assert.Equal(t, []string{settingsURL}, *opened)
	assert.Equal(t, settingsURL, strings.TrimSpace(ok(t, f, "settings", "acme", "--no-browser")))
	assert.Len(t, *opened, 1)

	before := len(changes(f))
	fails(t, f, exitcode.NotFound, "settings", "build")
	assert.Len(t, changes(f), before, "nothing asked for an integration without settings")
	stdout := ok(t, f, "settings", flag)
	assert.Contains(t, stdout, acmeID)
	assert.NotContains(t, stdout, buildID, "it has no settings")
}

func TestChanges(t *testing.T) {
	t.Parallel()
	f, _ := workspace(t)
	f.Answer("POST /integrations/{id}/approve", 200, acme())
	f.Answer("POST /integrations/{id}/webhooks/resume", 200, acme())
	f.Answer("DELETE /integrations/{id}", 204, nil)

	fails(t, f, exitcode.Usage, "approve", "acme")
	fails(t, f, exitcode.Usage, "rm", "acme")
	fails(t, f, exitcode.NotFound, "rm", "acme", "nothing", "--yes")
	assert.Contains(t, says(t, f, "approve", "build", "--yes"), "no update to approve")
	assert.Empty(t, changes(f))

	assert.Contains(t, says(t, f, "approve", acmeID, "--yes"), "update of Acme CI approved")
	assert.JSONEq(t, `{"manifest_digest":"sha-2"}`, sent(f, "/integrations/"+acmeID+"/approve")[0])
	assert.Contains(t, says(t, f, "webhook", "resume", "build"), "webhook of Build Bot resumed")
	assert.Contains(t, says(t, f, "rm", "acme", "build", "--yes"), "Build Bot removed")
	assert.Equal(t, []string{
		"POST /integrations/" + acmeID + "/approve", "POST /integrations/" + buildID + "/webhooks/resume",
		"DELETE /integrations/" + acmeID, "DELETE /integrations/" + buildID,
	}, changes(f))
}

func TestLogs(t *testing.T) {
	t.Parallel()
	f, _ := workspace(t)
	delivery := func(kind, state string, attempts int, more object) object {
		d := object{
			"event": eventID, "type": kind, "state": state, "attempts": attempts, "created_at": "2026-12-20T10:00:00Z",
			"delivered_at": nil, "dropped_reason": nil, "last_attempt_at": nil, "last_error": nil, "last_status": nil,
			"next_attempt_at": nil,
		}
		maps.Copy(d, more)
		return d
	}
	f.Answer("GET /integrations/{id}/deliveries", 200, object{"list": []object{
		delivery("task.created", "delivered", 1, object{"last_status": 200}),
		delivery("task.updated", "pending", 2, object{"last_status": 500, "last_error": "oops"}),
		delivery("task.deleted", "pending", 0, nil),
		delivery("task.closed", "dropped", 9, object{"dropped_reason": "expired"}),
	}})
	stdout := ok(t, f, "deliveries", "build")
	assert.Contains(t, stdout, "task.created\tdelivered\t1\t200")
	assert.Contains(t, stdout, "task.updated\twaiting\t2\t500 oops")
	assert.Contains(t, stdout, "dropped: failed for a day")
	stdout = ok(t, f, "deliveries", "build", "--failed")
	assert.NotContains(t, stdout, "task.created")
	assert.NotContains(t, stdout, "task.deleted")
	assert.Contains(t, stdout, "task.closed")
	assert.Equal(t, 1, strings.Count(ok(t, f, "deliveries", "build", "--failed", "--limit", "1", "-q"), "\n"))

	call := func(route, outcome string, status int, target any) object {
		return object{
			"id": eventID, "method": "GET", "route": route, "outcome": outcome, "status": status, "scope": "tasks:read",
			"duration_ms": 12, "created_at": "2026-12-20T10:00:00Z", "target": target,
		}
	}
	f.Answer("GET /integrations/{id}/calls", 200, object{"list": []object{
		call("/tasks/{id}", "ok", 200, object{"type": "tasks", "id": "42"}), call("/chats", "denied", 403, nil),
	}})
	stdout = ok(t, f, "calls", "acme")
	assert.Contains(t, stdout, "GET\t/tasks/{id}\t200\tok\ttasks:read\ttasks 42\t12 ms")
	stdout = ok(t, f, "calls", "acme", "--failed")
	assert.NotContains(t, stdout, "/tasks/{id}")
	assert.Contains(t, stdout, "/chats\t403\tnot allowed")
}

func TestScopes(t *testing.T) {
	t.Parallel()
	f, _ := workspace(t)
	assert.Contains(t, ok(t, f, "scopes"), "tasks:read\tRead the tasks")
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f, _ := workspace(t)
	assert.Contains(t, ok(t, f, "show", flag), buildID, "a name with a space completes as its id")
	stdout := ok(t, f, "approve", flag)
	assert.Contains(t, stdout, acmeID)
	assert.NotContains(t, stdout, buildID, "it has no update")
	assert.NotContains(t, ok(t, f, "webhook", "resume", flag), acmeID, "its webhook isn't paused")
}

func acme() object {
	return object{
		"id":                acmeID,
		"name":              "Acme CI",
		"handle":            "acme",
		"summary":           "Builds things",
		"state":             "update_pending",
		"bot":               adaID,
		"added_at":          "2026-12-01T10:00:00Z",
		"added_by":          adaID,
		"categories":        []string{"project_management"},
		"data_location":     []string{"FR"},
		"delivery":          "websocket",
		"events":            []string{"task.created"},
		"scopes":            []string{"tasks:read"},
		"license":           nil,
		"logo_url":          nil,
		"manifest_url":      manifest,
		"manifest_warning":  nil,
		"pricing":           "free",
		"publisher":         object{"name": "Acme", "email": "hi@acme.example.org"},
		"screenshots":       []any{},
		"setup_url":         "https://acme.example.org/setup",
		"settings_url":      "https://acme.example.org/settings",
		"can_open_settings": true,
		"stopped_by":        nil,
		"support":           nil,
		"webhook":           nil,
		"update": object{
			"added_events": []string{"task.closed"}, "added_scopes": []string{"tasks:write"}, "events": []string{},
			"manifest_digest": "sha-2", "name": "Acme CI", "scopes": []string{},
		},
	}
}

// workspace has two integrations: Acme CI, with an update to approve, and
// Build Bot, whose webhook is paused. It returns the links opened too.
func workspace(t *testing.T) (*testhelpers.SignedIn, *[]string) {
	t.Helper()
	f := testhelpers.SignIn(t, integrations.Command)
	opened := &[]string{}
	f.Sys.OpenURL = func(link string) error {
		*opened = append(*opened, link)
		return nil
	}
	build := acme()
	maps.Copy(build, object{
		"id": buildID, "name": "Build Bot", "handle": "build", "state": "webhooks_paused", "update": nil,
		"delivery": "webhook", "webhook_url": "https://build.example.org/hook", "webhook": object{
			"state": "paused", "paused_at": "2026-12-20T10:00:00Z", "failing_since": "2026-12-19T10:00:00Z",
			"pending": 3, "dropped": 1,
		},
		"settings_url": nil, "can_open_settings": false,
	})
	f.Answer("GET /integrations", 200, object{"count": 2, "max": 10, "list": []object{acme(), build}})
	f.Answer("GET /integrations/scopes", 200, object{"list": []object{
		{"scope": "tasks:read", "description": "Read the tasks"},
		{"scope": "tasks:write", "description": "Change the tasks"},
	}})
	seen := acme()
	seen["manifest_digest"] = "sha-1"
	f.Answer("POST /integrations/preview", 200, seen)
	f.Answer("GET /workspaces/members_batch", 200, object{"list": []object{{
		"user_id": adaID, "email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
		"since": "2026-12-01T10:00:00Z", "account": "active", "kind": "person",
	}}})
	return f, opened
}

// ok runs bp integrations, which must work, and returns its stdout.
func ok(t *testing.T, f *testhelpers.SignedIn, args ...string) string {
	t.Helper()
	code, stdout, stderr := f.Run(t, append([]string{"int"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stdout
}

// says runs bp integrations, which must work, and returns its messages.
func says(t *testing.T, f *testhelpers.SignedIn, args ...string) string {
	t.Helper()
	code, _, stderr := f.Run(t, append([]string{"int"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stderr
}

// fails runs bp integrations, which must fail with code.
func fails(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) {
	t.Helper()
	got, _, stderr := f.Run(t, append([]string{"int"}, args...)...)
	require.Equal(t, code, got, stderr)
}

// sent are the bodies of the POST requests to path.
func sent(f *testhelpers.SignedIn, path string) []string {
	var list []string
	for i, c := range f.Calls() {
		if c.Method == http.MethodPost && c.Path == path {
			list = append(list, f.Bodies()[i])
		}
	}
	return list
}

// changes are the requests that change something.
func changes(f *testhelpers.SignedIn) []string {
	var list []string
	for _, c := range f.Calls() {
		if c.Method != http.MethodGet {
			list = append(list, fmt.Sprintf("%s %s", c.Method, c.Path))
		}
	}
	return list
}
