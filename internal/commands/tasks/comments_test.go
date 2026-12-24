package tasks_test

import (
	"maps"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	threadID   = "0199b000-0000-7000-8000-000000000901"
	thread2ID  = "0199b000-0000-7000-8000-000000000902"
	comment1ID = "0199b000-0000-7000-8000-000000000911"
	comment2ID = "0199b000-0000-7000-8000-000000000912"
	comment3ID = "0199b000-0000-7000-8000-000000000913"
	threadsOf  = storePath + "/tasks/" + task1ID + "/threads"
	commentsOf = storePath + "/tasks/" + task1ID + "/comments/"
)

// comment is a comment of Ada saying text.
func comment(id, text string, fields map[string]any) map[string]any {
	out := map[string]any{
		"id": id, "author": testhelpers.UserID, "body": docID, "created_at": "2026-12-02T10:00:00Z",
		"edited_at": nil, "deleted_at": nil, "reactions": []any{},
		"content": map[string]any{"type": "doc", "content": []any{map[string]any{
			"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": text}},
		}}},
	}
	maps.Copy(out, fields)
	return out
}

var threads = map[string]any{"list": []any{
	map[string]any{
		"id": threadID, "task": task1ID, "created_at": "2026-12-02T10:00:00Z", "created_by": testhelpers.UserID,
		"status_change": nil,
		"comments": []any{
			comment(comment1ID, "First draft is up.", map[string]any{
				"markdown":  "First **draft** is up.\n",
				"reactions": []any{map[string]any{"emoji": "👍", "users": []any{testhelpers.UserID}}},
			}),
			comment(
				comment2ID,
				"Thanks!",
				map[string]any{"markdown": "Thanks!\n", "edited_at": "2026-12-02T11:00:00Z"},
			),
		},
	},
	map[string]any{
		"id": thread2ID, "task": task1ID, "created_at": "2026-12-03T10:00:00Z", "created_by": testhelpers.UserID,
		"status_change": map[string]any{"kind": "complete", "activity": nil, "name": nil, "status": nil},
		"comments":      []any{comment(comment3ID, "Done.", map[string]any{"deleted_at": "2026-12-03T11:00:00Z"})},
	},
}}

func TestComments(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /projects/tasks/by_number/1", http.StatusOK, writeNotes)
	f.Answer("GET "+threadsOf, http.StatusOK, threads)
	f.Answer("GET /documents/"+docID+"/versions", http.StatusOK, map[string]any{"list": []any{}})

	code, stdout, stderr := f.Run(t, "t", "c", "ls", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "**1.1** Ada Lovelace · 2026-12-02")
	assert.Contains(t, stdout, "First **draft** is up.\n\n👍 1", "the server's Markdown")
	assert.Contains(t, stdout, ", edited\n\nThanks!")
	assert.Equal(t, "markdown=true", f.Calls()[1].Query)
	assert.Contains(t, stdout, "---\n\n*On its completion*\n\n**2.1**")
	assert.Contains(t, stdout, "*deleted*")
	assert.NotContains(t, stdout, "Done.")

	code, stdout, stderr = f.Run(t, "t", "show", "1", "--comments")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\n## Comments\n\n**1.1** Ada Lovelace")

	code, stdout, stderr = f.Run(t, "t", "c", "ls", "1", "--jq", ".[0].comments[1].id")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\""+comment2ID+"\"\n", stdout)
}

func TestComment(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /projects/tasks/by_number/1", http.StatusOK, writeNotes)
	f.Answer("GET "+threadsOf, http.StatusOK, threads)
	f.Answer("POST "+threadsOf, http.StatusCreated, threads["list"].([]any)[0])
	f.Answer("POST "+threadsOf+"/"+threadID+"/comments", http.StatusCreated, comment(comment2ID, "x", nil))

	code, _, stderr := f.Run(t, "t", "cm", "1", "-b", "Looks **good**.")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment added to #1")
	assert.JSONEq(t, `{"markdown": "Looks **good**."}`, sent(f)[0])

	code, _, stderr = f.Run(t, "t", "cm", "1", "--reply-to", "1.2", "-b", "Agreed.")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment 1.3 added to #1")
	assert.JSONEq(t, `{"markdown": "Agreed."}`, sent(f)[1])

	code, _, stderr = f.Run(t, "t", "cm", "1", "-r", comment1ID, "-b", "By id.")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment 1.3 added to #1")

	code, _, _ = f.Run(t, "t", "cm", "1", "-r", "3", "-b", "Lost.")
	assert.Equal(t, exitcode.NotFound, code)
	for _, args := range [][]string{
		{"cm", "1"},
		{"cm", "1", "-b", "  "},
		{"cm"},
	} {
		code, _, _ = f.Run(t, append([]string{"t"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
	assert.Len(t, sent(f), 3)
}

func TestCommentChanges(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /projects/tasks/by_number/1", http.StatusOK, writeNotes)
	f.Answer("GET "+threadsOf, http.StatusOK, threads)
	f.Answer("PATCH "+commentsOf+comment2ID, http.StatusOK, comment(comment2ID, "Thanks a lot!", nil))
	f.Answer("DELETE "+commentsOf+comment2ID, http.StatusNoContent, nil)
	f.Answer("PUT "+commentsOf+comment1ID+"/reactions/🎉", http.StatusNoContent, nil)
	f.Answer("DELETE "+commentsOf+comment1ID+"/reactions/👍", http.StatusNoContent, nil)

	code, _, stderr := f.Run(t, "t", "c", "edit", "1", "1.2", "-b", "Thanks a lot!")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment 1.2 changed")
	assert.JSONEq(t, `{"markdown": "Thanks a lot!"}`, sent(f)[0])

	code, _, stderr = f.Run(t, "t", "c", "edit", "1", "1.2", "-b", "Thanks!")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment 1.2 unchanged")
	assert.Len(t, sent(f), 1)

	code, _, stderr = f.Run(t, "t", "c", "edit", "1", "1.1", "-b", "First **draft** is up.")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment 1.1 unchanged", "compared with its Markdown")

	code, _, _ = f.Run(t, "t", "c", "rm", "1", "1.2")
	assert.Equal(t, exitcode.Usage, code, "plain mode asks for --yes")
	code, _, stderr = f.Run(t, "-y", "t", "c", "rm", "1", "1.2")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment 1.2 deleted")

	code, _, stderr = f.Run(t, "t", "c", "react", "1", "1", "🎉")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "🎉 added to the comment 1.1")
	code, _, stderr = f.Run(t, "t", "c", "unreact", "1", "1.1", "👍")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "👍 taken back from the comment 1.1")

	code, _, _ = f.Run(t, "t", "c", "react", "1", "1.1")
	assert.Equal(t, exitcode.Usage, code)
	code, _, _ = f.Run(t, "t", "c", "edit", "1", "9.9", "-b", "x")
	assert.Equal(t, exitcode.NotFound, code)
}

func TestPages(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /projects/tasks/by_number/1", http.StatusOK, writeNotes)
	f.Answer("GET /documents", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": docID, "name": "Release notes", "access": "edit", "profile": "page",
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-05T10:00:00Z",
	}}})
	f.Answer("GET /documents/tree", http.StatusOK, map[string]any{"documents": []any{
		map[string]any{"id": docID, "name": "Release notes"},
	}})
	f.Answer("GET /documents/"+versionID, http.StatusOK, map[string]any{"id": versionID})
	f.Answer("GET /documents/"+docID, http.StatusOK, map[string]any{"id": docID, "name": "Release notes"})
	f.Answer("PUT /documents/"+versionID+"/tasks/"+task1ID, http.StatusNoContent, nil)
	f.Answer("PUT /documents/"+docID+"/tasks/"+task1ID, http.StatusNoContent, nil)
	f.Answer("DELETE /documents/"+docID+"/tasks/"+task1ID, http.StatusNoContent, nil)

	code, stdout, stderr := f.Run(t, "t", "pages", "ls", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, docID+"\tRelease notes\t2026-12-05")
	assert.Equal(t, "task="+task1ID, f.Calls()[1].Query)

	code, _, stderr = f.Run(t, "t", "pages", "link", "1", versionID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "1 page linked to #1")
	code, _, stderr = f.Run(t, "t", "pages", "unlink", "1", docID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "1 page unlinked from #1")

	code, _, stderr = f.Run(t, "t", "pages", "link", "1", "release notes")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "1 page linked to #1", "a page is named by its path too")

	code, _, stderr = f.Run(t, "t", "pages", "link", "1", "Specs/roadmap")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no folder Specs")
}
