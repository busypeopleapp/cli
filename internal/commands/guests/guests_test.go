package guests_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/guests"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	pageID    = "0199a000-0000-7000-8000-00000000a101"
	callID    = "0199a000-0000-7000-8000-00000000a102"
	eventID   = "0199a000-0000-7000-8000-00000000a103"
	revokedID = "0199a000-0000-7000-8000-00000000a104"
	adaID     = "0199a000-0000-7000-8000-00000000a105"
)

type object = map[string]any

func TestList(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	stdout := ok(t, f, "ls")
	assert.Contains(t, stdout, pageID+"\tclient@example.org\tYan\tOffer\taccepted\t")
	assert.Contains(t, stdout, "\tAda Lovelace")
	assert.Contains(t, stdout, "client@example.org\t\tthe call of #general\tpending")
	assert.Contains(t, stdout, "zoe@example.org\t\tthe call of an event\tpending", "a private event has no title")
	assert.Contains(t, stdout, "old@example.org\t\tOffer\trevoked")

	stdout = ok(t, f, "ls", "--state", "revoked")
	assert.Contains(t, stdout, "old@example.org")
	assert.NotContains(t, stdout, "client@example.org")
	fails(t, f, exitcode.Usage, "ls", "--state", "gone")
	fails(t, f, exitcode.Usage, "ls", "client@example.org")
}

func TestRevoke(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	f.Answer("DELETE /guests/{id}", 204, nil)
	fails(t, f, exitcode.Usage, "revoke")
	fails(t, f, exitcode.Usage, "revoke", "client@example.org")
	fails(t, f, exitcode.NotFound, "revoke", "old@example.org", "--yes")
	fails(t, f, exitcode.NotFound, "revoke", "client@example.org", "who@example.org", "--yes")
	assert.Empty(t, revoked(f), "nothing done before every guest is found and the question answered")

	code, _, stderr := f.Run(t, "guests", "revoke", "Client@example.org", pageID, "--yes")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "invitation of client@example.org to Offer revoked")
	assert.Contains(t, stderr, "invitation of client@example.org to the call of #general revoked")
	assert.ElementsMatch(t, []string{pageID, callID}, revoked(f), "each of their invitations, once")

	ok(t, f, "rm", eventID, "--yes")
	assert.Equal(t, eventID, revoked(f)[2])
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	stdout := ok(t, f, "revoke", "--generate-shell-completion")
	assert.Contains(t, stdout, "client@example.org")
	assert.Contains(t, stdout, "zoe@example.org")
	assert.NotContains(t, stdout, "old@example.org")
}

func invitation(id, email, state string, more object) object {
	g := object{
		"id": id, "email": email, "name": "", "state": state, "kind": "page", "can_approve": false,
		"created_at": "2026-12-20T10:00:00Z", "expires_at": nil, "opened_at": nil, "revoked_at": nil,
		"invited_by": nil, "document": nil, "chat": nil, "event": nil,
	}
	maps.Copy(g, more)
	return g
}

// workspace has a guest invited to a page and to a call, one to the call
// of a private event, and one no longer invited.
func workspace(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, guests.Command)
	page := object{"id": adaID, "name": "Offer"}
	all := []object{
		invitation(pageID, "client@example.org", "accepted", object{
			"name": "Yan", "document": page, "invited_by": adaID, "can_approve": true,
		}),
		invitation(callID, "client@example.org", "pending", object{
			"kind": "call", "chat": object{"id": adaID, "name": "general"},
		}),
		invitation(eventID, "zoe@example.org", "pending", object{
			"kind": "call", "event": object{"id": adaID, "title": nil},
		}),
		invitation(revokedID, "old@example.org", "revoked", object{"document": page}),
	}
	f.Instance.Handle("GET /guests", func(w http.ResponseWriter, r *http.Request) {
		found := []object{}
		for _, g := range all {
			if state := r.URL.Query().Get("state"); state == "" || state == g["state"] {
				found = append(found, g)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(object{"list": found})
	})
	f.Answer("GET /workspaces/members_batch", 200, object{"list": []object{{
		"user_id": adaID, "email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
		"since": "2026-12-01T10:00:00Z", "account": "active", "kind": "person",
	}}})
	return f
}

// ok runs bp guests, which must work, and returns its stdout.
func ok(t *testing.T, f *testhelpers.SignedIn, args ...string) string {
	t.Helper()
	code, stdout, stderr := f.Run(t, append([]string{"guests"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stdout
}

// fails runs bp guests, which must fail with code.
func fails(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) {
	t.Helper()
	got, _, stderr := f.Run(t, append([]string{"guests"}, args...)...)
	require.Equal(t, code, got, stderr)
}

// revoked are the ids of the invitations revoked.
func revoked(f *testhelpers.SignedIn) []string {
	var ids []string
	for _, c := range f.Calls() {
		if id, found := strings.CutPrefix(c.Path, "/guests/"); found && c.Method == http.MethodDelete {
			ids = append(ids, id)
		}
	}
	return ids
}
