package docs_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	bobID       = testhelpers.BobID
	welcomeV2ID = "0199b000-0000-7000-8000-000000000e01"
	welcomeV1ID = "0199b000-0000-7000-8000-000000000e02"
	blockID     = "0199b000-0000-7000-8000-000000000e03"
	otherID     = "0199b000-0000-7000-8000-000000000e04"
)

// answerVersions gives the page Welcome two versions: the second one
// changed a paragraph, added one and removed one, through an AI app.
func answerVersions(f *testhelpers.SignedIn) {
	f.Answer("GET /documents/"+welcomeID+"/versions", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"id": welcomeV2ID, "version": 2, "document": welcomeID, "created_at": "2026-12-06T09:00:00Z",
			"created_by": bobID, "via_app": map[string]any{"name": "Claude"},
			"diff": map[string]any{
				blockID: map[string]any{"action": "update", "from": "Hello", "to": "Hello all"},
				otherID: map[string]any{"action": "create", "to": "New line"},
				oldID:   map[string]any{"action": "delete", "from": "Gone"},
			},
		},
		map[string]any{
			"id": welcomeV1ID, "version": 1, "document": welcomeID, "created_at": "2026-12-05T09:00:00Z",
			"diff": map[string]any{},
		},
	}})
	f.Answer("GET /documents/"+welcomeID+"/versions/"+welcomeV2ID, http.StatusOK, map[string]any{
		"id": welcomeV2ID, "version": 2, "markdown": "Hello all\n\nNew line\n",
		"content": map[string]any{"type": "doc", "content": []any{
			map[string]any{"type": "paragraph", "attrs": map[string]any{"busypeople.id": blockID},
				"content": []any{map[string]any{"type": "text", "text": "Hello all"}}},
			map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "No id"}}},
		}},
	})
	f.Answer("GET /documents/"+welcomeID+"/versions/"+welcomeV1ID, http.StatusOK, map[string]any{
		"id": welcomeV1ID, "version": 1, "markdown": "Hello\n\nGone\n",
	})
	f.Answer("POST /documents/"+welcomeID+"/versions/"+welcomeV1ID+"/restore", http.StatusCreated,
		map[string]any{"id": "0199b000-0000-7000-8000-000000000e05", "version": 3, "document": welcomeID})
	f.Answer("GET /documents/"+welcomeID+"/blocks/"+blockID+"/history", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"id": "0199b000-0000-7000-8000-000000000e06", "block_type": "paragraph", "markdown": "Hello all",
			"created_by": bobID, "created_at": "2026-12-06T09:00:00Z",
		},
		map[string]any{
			"id": "0199b000-0000-7000-8000-000000000e07", "block_type": "paragraph", "markdown": "Hello",
			"created_at": "2026-12-05T09:00:00Z",
		},
	}})
	answerNames(f)
}

// answerNames answers the names of the members: Bob's.
func answerNames(f *testhelpers.SignedIn) {
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"user_id": bobID, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin",
	}}})
}

func TestVersions(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerVersions(f)

	code, stdout, stderr := f.Run(t, "d", "versions", "ls", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "2\t2026-12-06 ")
	assert.Contains(t, stdout, "\tBob Martin\tClaude\t+1 ~1 -1\n", "the changes counted, the member and the app named")
	assert.Contains(t, stdout, "\t\t\t+0 ~0 -0\n", "nobody for a version saved before it was recorded")

	code, stdout, stderr = f.Run(t, "d", "v", "show", "Welcome", "1", "--raw")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "Hello\n\nGone\n", stdout)

	code, _, stderr = f.Run(t, "d", "v", "show", "Welcome", "7")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no version 7")

	code, _, stderr = f.Run(t, "d", "v", "show", "Welcome", "latest")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "latest is no version number")
}

func TestVersionsAuthorGone(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /documents/"+welcomeID+"/versions", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": welcomeV1ID, "version": 1, "document": welcomeID, "created_at": "2026-12-05T09:00:00Z",
		"created_by": bobID, "diff": map[string]any{},
	}}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{}})
	code, stdout, stderr := f.Run(t, "d", "versions", "ls", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\t"+bobID+"\t\t+0 ~0 -0\n", "their id")
}

func TestVersionDiff(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerVersions(f)

	code, stdout, stderr := f.Run(t, "d", "v", "diff", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Changes of version 2:")
	assert.Contains(t, stdout, "```diff\n+ New line\n\n- Hello\n+ Hello all\n\n- Gone\n```",
		"added, changed then removed blocks")

	code, stdout, stderr = f.Run(t, "--json", "d", "v", "diff", "Welcome", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	var out struct {
		Version int64 `json:"version"`
		Changes []any `json:"changes"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &out), stdout)
	assert.Equal(t, int64(1), out.Version)
	assert.Empty(t, out.Changes)

	code, stdout, stderr = f.Run(t, "d", "v", "diff", "Welcome", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Version 1 changed no block.")
}

func TestVersionRestore(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerVersions(f)

	code, _, stderr := f.Run(t, "d", "v", "restore", "Welcome", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "version 1 of page Welcome restored: now version 3")
	sent(t, f, http.MethodPost, "/documents/"+welcomeID+"/versions/"+welcomeV1ID+"/restore")

	code, _, _ = f.Run(t, "d", "v", "restore", "Welcome")
	assert.Equal(t, exitcode.Usage, code)
}

func TestHistory(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerVersions(f)

	code, stdout, stderr := f.Run(t, "d", "history", "Welcome", blockID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "2026-12-06")
	assert.Contains(t, stdout, "Bob Martin")
	assert.Contains(t, stdout, "Hello all")
	assert.Contains(t, stdout, "Hello\n")

	code, _, stderr = f.Run(t, "d", "history", "Welcome", "first")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "first is no block id")

	code, stdout, stderr = f.Run(t, "d", "history", "Welcome", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, blockID+":paragraph: Hello all\n", "the blocks with an id, with their text")
	assert.NotContains(t, stdout, "No id")
}
