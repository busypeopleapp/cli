package docs_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
)

const (
	categoryID  = "0199b000-0000-7000-8000-000000000b01"
	draftID     = "0199b000-0000-7000-8000-000000000b02"
	reviewedID  = "0199b000-0000-7000-8000-000000000b03"
	categoryXID = "0199b000-0000-7000-8000-000000000b04"
)

// pageLabel is the label stage::value as the API answers it.
func pageLabel(valueID, value string) map[string]any {
	return map[string]any{
		"id":       valueID,
		"category": map[string]any{"id": categoryID, "name": "stage", "short": "st"},
		"value":    map[string]any{"id": valueID, "name": value, "category": categoryID},
	}
}

func TestProperties(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerNames(f)
	path := "/documents/" + welcomeID + "/properties"
	f.Answer("GET "+path, http.StatusOK, map[string]any{
		"status": "draft", "review_date": "2026-12-31", "reviewers": []any{bobID},
		"labels": []any{pageLabel(draftID, "draft")}, "template": false,
	})
	f.Answer("PUT "+path, http.StatusOK, map[string]any{"labels": []any{}, "reviewers": []any{}})

	code, stdout, stderr := f.Run(t, "d", "properties", "get", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Status: draft\n")
	assert.Contains(t, stdout, "Review by: 2026-12-31\n")
	assert.Contains(t, stdout, "Reviewers: Bob Martin\n")
	assert.Contains(t, stdout, "Labels: stage::draft\n")

	code, _, stderr = f.Run(t, "d", "props", "set", "Welcome", "--status", "in_review",
		"--rm-label", "ST::Draft", "--add-label", "stage::reviewed", "--rm-reviewer", "bob@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "properties of page Welcome changed")
	assert.Equal(t, map[string]any{
		"status": "in_review", "review_date": "2026-12-31", "reviewers": []any{},
		"labels": []any{"stage::reviewed"},
	}, sent(t, f, http.MethodPut, path), "what the flags don't change kept")

	code, _, stderr = f.Run(t, "d", "props", "set", "Welcome", "--status", "none", "--review-date", "none")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{
		"reviewers": []any{bobID}, "labels": []any{draftID},
	}, sent(t, f, http.MethodPut, path), "none clears")

	code, _, stderr = f.Run(t, "d", "props", "set", "Welcome")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "nothing to change")

	code, _, stderr = f.Run(t, "d", "props", "set", "Welcome", "--status", "done")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "done is no status")

	code, _, stderr = f.Run(t, "d", "props", "set", "Welcome", "--review-date", "soon")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "expected a day")
}

func TestPageLabels(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /documents/labels", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": categoryID, "name": "stage", "short": "st", "multiple": false,
		"values": []any{map[string]any{"id": draftID, "name": "draft", "category": categoryID}},
	}}})
	f.Answer("POST /documents/labels", http.StatusCreated, map[string]any{"id": categoryXID, "name": "team"})
	f.Answer("POST /documents/labels/"+categoryXID+"/values", http.StatusCreated,
		map[string]any{"id": reviewedID, "name": "web", "category": categoryXID})
	f.Answer("DELETE /documents/labels/"+categoryID+"/values/"+draftID, http.StatusNoContent, nil)

	code, stdout, stderr := f.Run(t, "d", "labels", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, categoryID+"\tstage\tst\tdraft\tno\t")

	code, _, stderr = f.Run(t, "d", "lb", "add", "team", "web", "--multiple")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "label category team added")
	assert.Equal(t, map[string]any{"name": "team", "multiple": true}, sent(t, f, http.MethodPost, "/documents/labels"))
	assert.Equal(
		t,
		map[string]any{"name": "web"},
		sent(t, f, http.MethodPost, "/documents/labels/"+categoryXID+"/values"),
	)

	code, _, stderr = f.Run(t, "--yes", "d", "lb", "values", "rm", "stage", "draft")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "label stage::draft deleted")

	code, _, _ = f.Run(t, "d", "lb", "values", "rm", "stage")
	assert.Equal(t, exitcode.Usage, code, "no project argument, but the category and the value")

	code, stdout, stderr = f.Run(t, "d", "props", "set", "Welcome", "--add-label", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, `stage\:\:draft`)
}

func TestLinks(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PUT /documents/"+welcomeID+"/projects/{project}", http.StatusNoContent, nil)
	f.Answer("DELETE /documents/"+welcomeID+"/tasks/{task}", http.StatusNoContent, nil)

	code, _, stderr := f.Run(t, "d", "link", "Welcome", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome linked to store")
	sent(t, f, http.MethodPut, "/documents/"+welcomeID+"/projects/"+storeID)

	code, _, stderr = f.Run(t, "d", "unlink", "Welcome", "--task", "#1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome unlinked from #1")

	code, _, stderr = f.Run(t, "d", "link", "Welcome")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "give --project or --task")
}

func TestBacklinks(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /documents/"+welcomeID+"/backlinks", http.StatusOK,
		map[string]any{"list": []any{page(roadmapID, "Roadmap")}})

	code, stdout, stderr := f.Run(t, "d", "backlinks", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, roadmapID+"\tRoadmap\t")
}

func TestReadFirst(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerAccess(f)
	pinned := map[string]any{"list": []any{page(welcomeID, "Welcome"), page(roadmapID, "Roadmap")}}
	f.Answer("GET /documents/start-here", http.StatusOK, pinned)
	f.Answer("GET /workspaces/groups/"+designID+"/start-here", http.StatusOK, pinned)
	f.Answer("PUT /documents/"+welcomeID+"/start-here", http.StatusNoContent, nil)
	f.Answer("DELETE /projects/"+storeID+"/start-here/"+welcomeID, http.StatusNoContent, nil)
	f.Answer("PUT /workspaces/groups/"+designID+"/start-here/order", http.StatusNoContent, nil)

	code, stdout, stderr := f.Run(t, "d", "read-first", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "1\t"+welcomeID+"\tWelcome\t")
	assert.Contains(t, stdout, "2\t"+roadmapID+"\tRoadmap\t")

	code, _, stderr = f.Run(t, "d", "rf", "ls", "--group", "design", "--all")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, called(t, f, http.MethodGet, "/workspaces/groups/"+designID+"/start-here").Query, "all=true")

	code, _, stderr = f.Run(t, "d", "rf", "pin", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome pinned to read first in team.example.com")

	code, _, stderr = f.Run(t, "d", "rf", "unpin", "Welcome", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "page Welcome unpinned from store")

	code, _, stderr = f.Run(t, "d", "rf", "order", "Specs/Roadmap", "Welcome", "--group", "design")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{"ids": []any{roadmapID, welcomeID}},
		sent(t, f, http.MethodPut, "/workspaces/groups/"+designID+"/start-here/order"))

	code, _, stderr = f.Run(t, "d", "rf", "ls", "--group", "design", "--project", "store")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "not both")
}

func TestApprovals(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerVersions(f)
	path := "/documents/" + welcomeID + "/approvals"
	f.Answer("GET "+path, http.StatusOK, map[string]any{"version": 2, "list": []any{
		map[string]any{"version": 2, "user": bobID, "decision": "approved", "note": "Fine",
			"created_at": "2026-12-06T11:00:00Z"},
		map[string]any{"version": 2, "guest": map[string]any{"id": guestID, "name": "", "email": "client@example.org"},
			"decision": "changes_requested", "created_at": "2026-12-06T12:00:00Z"},
	}})
	f.Answer("PUT "+path, http.StatusOK, map[string]any{"version": 2, "decision": "approved"})

	code, stdout, stderr := f.Run(t, "d", "approvals", "ls", "Welcome", "-V", "2")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "2\tBob Martin\tapproved\tFine\t")
	assert.Contains(t, stdout, "2\tclient@example.org\tchanges_requested\t\t")
	assert.Contains(t, called(t, f, http.MethodGet, path).Query, "version=2")

	code, _, stderr = f.Run(t, "d", "approvals", "approve", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "version 2 of Welcome approved", "the latest version by default")
	assert.Equal(t, map[string]any{"version": float64(2), "decision": "approved"}, sent(t, f, http.MethodPut, path))

	code, _, stderr = f.Run(t, "d", "approvals", "request-changes", "Welcome", "-V", "1", "--note", "Add the dates")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "changes asked for version 1 of Welcome")
	assert.Equal(t, map[string]any{"version": float64(1), "decision": "changes_requested", "note": "Add the dates"},
		sent(t, f, http.MethodPut, path))
}
