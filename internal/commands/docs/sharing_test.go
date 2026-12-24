package docs_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	designID = "0199b000-0000-7000-8000-000000000a01"
	guestID  = "0199b000-0000-7000-8000-000000000a02"
)

// answerAccess gives the page Welcome its own access (the workspace's
// members view, Bob edits) and one from the folder Specs (the group
// design comments), and the workspace the group design.
func answerAccess(f *testhelpers.SignedIn) {
	f.Answer("GET /workspaces/groups", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": designID, "name": "design", "members_count": 2,
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}}})
	f.Answer("GET /documents/folders/"+specsID, http.StatusOK, map[string]any{
		"id": specsID, "name": "Specs", "access": "manage",
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-02T10:00:00Z",
	})
	f.Answer("GET /documents/folders/"+specsID+"/path", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"id": specsID, "name": "Specs"},
	}})
	access := map[string]any{
		"restricted": false, "access": "manage",
		"entries": []any{
			map[string]any{"id": oldID, "principal": "workspace_members", "level": "view", "source": "page",
				"created_at": "2026-12-01T10:00:00Z"},
			map[string]any{
				"id":           createdID,
				"principal":    "user",
				"principal_id": bobID,
				"level":        "edit",
				"source":       "page",
				"created_at":   "2026-12-01T10:00:00Z",
			},
		},
		"inherited": []any{
			map[string]any{"id": trashedID, "principal": "group", "principal_id": designID, "level": "comment",
				"source": "folder", "folder": specsID, "created_at": "2026-12-01T10:00:00Z"},
		},
	}
	f.Answer("GET /documents/"+welcomeID+"/access", http.StatusOK, access)
	f.Answer("PUT /documents/"+welcomeID+"/access", http.StatusOK, access)
	answerNames(f)
}

func TestAccess(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerAccess(f)

	code, stdout, stderr := f.Run(t, "d", "access", "get", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Restricted: no\n")
	assert.Contains(t, stdout, "Workspace members: view\n")
	assert.Contains(t, stdout, "Bob Martin: edit\n")
	assert.Contains(t, stdout, "Group design: comment, from /Specs\n")
}

func TestAccessSet(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerAccess(f)
	path := "/documents/" + welcomeID + "/access"

	code, _, stderr := f.Run(t, "d", "access", "set", "Welcome",
		"--member", "bob@example.com=none", "--group", "design=edit", "--project", "store=view", "--restricted")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "access of page Welcome changed")
	assert.Equal(t, map[string]any{
		"restricted": true,
		"entries": []any{
			map[string]any{"principal": "workspace_members", "principal_id": nil, "level": "view"},
			map[string]any{"principal": "group", "principal_id": designID, "level": "edit"},
			map[string]any{"principal": "project_members", "principal_id": testhelpers.StoreID, "level": "view"},
		},
	}, sent(t, f, http.MethodPut, path), "the others kept, Bob's taken away")

	code, _, stderr = f.Run(t, "d", "access", "set", "Welcome", "--workspace", "edit")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{
		"restricted": false,
		"entries": []any{
			map[string]any{"principal": "user", "principal_id": bobID, "level": "edit"},
			map[string]any{"principal": "workspace_members", "principal_id": nil, "level": "edit"},
		},
	}, sent(t, f, http.MethodPut, path))

	code, _, stderr = f.Run(t, "d", "access", "set", "Welcome")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "nothing to change")

	code, _, stderr = f.Run(t, "d", "access", "set", "Welcome", "--group", "design=owner")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "owner is no level")

	code, _, stderr = f.Run(t, "d", "access", "set", "Welcome", "--member", "bob")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "expected name=level")
}

func TestOwners(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PUT /documents/"+welcomeID+"/owners/"+bobID, http.StatusNoContent, nil)
	f.Answer("DELETE /documents/"+welcomeID+"/owners/"+bobID, http.StatusNoContent, nil)

	code, _, stderr := f.Run(t, "d", "owners", "add", "Welcome", "bob@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "Bob Martin owns page Welcome")

	code, _, stderr = f.Run(t, "d", "owners", "rm", "Welcome", "bob@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "Bob Martin no longer owns page Welcome")

	code, _, _ = f.Run(t, "d", "owners", "add", "Welcome")
	assert.Equal(t, exitcode.Usage, code)
}

func TestGuests(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	base := "/documents/" + welcomeID + "/guests"
	guests := map[string]any{"list": []any{map[string]any{
		"id": guestID, "email": "client@example.org", "name": "Client", "state": "pending", "can_approve": true,
		"created_at": "2026-12-01T10:00:00Z", "expires_at": "2026-12-31T10:00:00Z",
	}}}
	f.Answer("GET "+base, http.StatusOK, guests)
	f.Answer("POST "+base, http.StatusCreated, guests)
	f.Answer("DELETE "+base+"/"+guestID, http.StatusNoContent, nil)

	code, stdout, stderr := f.Run(t, "d", "guests", "ls", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, guestID+"\tclient@example.org\tClient\tpending\tyes\t2026-12-31")

	code, _, stderr = f.Run(t, "d", "guests", "invite", "Welcome", "client@example.org", "boss@example.org",
		"--can-approve")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "2 guests invited to Welcome")
	assert.Equal(t, map[string]any{
		"emails": []any{"client@example.org", "boss@example.org"}, "can_approve": true,
	}, sent(t, f, http.MethodPost, base))

	code, _, stderr = f.Run(t, "d", "guests", "revoke", "Welcome", "client@example.org")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "invitation of client@example.org revoked")

	code, _, stderr = f.Run(t, "d", "guests", "revoke", "Welcome", "nobody@example.org")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no guest nobody@example.org")
}

func TestEditors(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerNames(f)
	f.Answer("GET /documents/"+welcomeID+"/editors", http.StatusOK, map[string]any{"editors": []any{bobID}})
	f.Answer("GET /documents/"+roadmapID+"/editors", http.StatusOK, map[string]any{"editors": []any{}})

	code, stdout, stderr := f.Run(t, "d", "editors", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "ID\tNAME\n"+bobID+"\tBob Martin\n", stdout)

	code, stdout, stderr = f.Run(t, "d", "editors", "Specs/Roadmap")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, stdout, "nobody")
}
