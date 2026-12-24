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
	threadID  = "0199b000-0000-7000-8000-000000000f01"
	thread2ID = "0199b000-0000-7000-8000-000000000f02"
	commentID = "0199b000-0000-7000-8000-000000000f03"
	replyID   = "0199b000-0000-7000-8000-000000000f04"
	lastID    = "0199b000-0000-7000-8000-000000000f05"
)

// answerThreads gives the page Welcome two threads: Bob's comment and a
// reply on a quote, then a resolved one.
func answerThreads(f *testhelpers.SignedIn) {
	base := "/documents/" + welcomeID
	f.Answer("GET "+base+"/threads", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"id": threadID, "anchor": "text", "quote": "Ship the cart", "created_at": "2026-12-06T09:00:00Z",
			"comments": []any{
				map[string]any{
					"id":         commentID,
					"author":     bobID,
					"markdown":   "Which **cart**?",
					"created_at": "2026-12-06T09:00:00Z",
					"reactions":  []any{map[string]any{"emoji": "👍", "users": []any{bobID}}},
				},
				map[string]any{
					"id":         replyID,
					"author":     bobID,
					"markdown":   "The new one",
					"created_at": "2026-12-06T10:00:00Z",
				},
			},
		},
		map[string]any{
			"id":          thread2ID,
			"anchor":      "page",
			"created_at":  "2026-12-07T09:00:00Z",
			"resolved_at": "2026-12-08T09:00:00Z",
			"comments": []any{
				map[string]any{"id": lastID, "author": bobID, "markdown": "Done", "created_at": "2026-12-07T09:00:00Z"},
			},
		},
	}})
	f.Answer("POST "+base+"/threads", http.StatusCreated, map[string]any{"id": threadID})
	f.Answer("POST "+base+"/threads/"+threadID+"/comments", http.StatusCreated, map[string]any{"id": lastID})
	f.Answer("POST "+base+"/threads/"+thread2ID+"/reopen", http.StatusOK, map[string]any{"id": thread2ID})
	f.Answer("POST "+base+"/threads/"+threadID+"/resolve", http.StatusOK, map[string]any{"id": threadID})
	f.Answer("PATCH "+base+"/comments/"+replyID, http.StatusOK, map[string]any{"id": replyID})
	f.Answer("DELETE "+base+"/comments/"+lastID, http.StatusNoContent, nil)
	f.Answer("PUT "+base+"/comments/"+commentID+"/reactions/{emoji}", http.StatusNoContent, nil)
	answerNames(f)
}

func TestComments(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerThreads(f)

	code, stdout, stderr := f.Run(t, "d", "comments", "ls", "Welcome")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "*on “Ship the cart”*")
	assert.Contains(t, stdout, "**1.1** Bob Martin · 2026-12-06")
	assert.Contains(t, stdout, "Which **cart**?")
	assert.Contains(t, stdout, "👍 1")
	assert.Contains(t, stdout, "**1.2** Bob Martin")
	assert.Contains(t, stdout, "*resolved*")
	assert.Contains(t, stdout, "**2.1**")

	code, stdout, stderr = f.Run(t, "d", "cm", "ls", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Welcome:page")
}

func TestCommentWrite(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerThreads(f)
	base := "/documents/" + welcomeID

	code, _, stderr := f.Run(t, "d", "cm", "add", "Welcome", "--body", "Looks good", "--block", blockID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment added to Welcome")
	assert.Equal(
		t,
		map[string]any{"markdown": "Looks good", "block": blockID},
		sent(t, f, http.MethodPost, base+"/threads"),
	)

	code, _, stderr = f.Run(t, "d", "cm", "add", "Welcome", "--body", "x", "--block", "top")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "top is no block id")

	code, _, stderr = f.Run(t, "d", "cm", "add", "Welcome")
	assert.Equal(t, exitcode.Usage, code, "no text and no editor outside the interactive mode")
	assert.Contains(t, stderr, "give the text with --body")

	code, _, stderr = f.Run(t, "d", "cm", "reply", "Welcome", "1", "--body", "Agreed")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment 1.3 added to Welcome")
	assert.Equal(
		t,
		map[string]any{"markdown": "Agreed"},
		sent(t, f, http.MethodPost, base+"/threads/"+threadID+"/comments"),
	)

	code, _, stderr = f.Run(t, "d", "cm", "edit", "Welcome", "1.2", "--body", "The old one")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment 1.2 changed")
	assert.Equal(t, map[string]any{"markdown": "The old one"}, sent(t, f, http.MethodPatch, base+"/comments/"+replyID))

	code, _, stderr = f.Run(t, "d", "cm", "edit", "Welcome", replyID, "--body", "The new one")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "comment 1.2 unchanged", "a comment by id too")

	code, _, stderr = f.Run(t, "--yes", "d", "cm", "rm", "Welcome", "2.1")
	require.Equal(t, exitcode.OK, code, stderr)
	sent(t, f, http.MethodDelete, base+"/comments/"+lastID)

	code, _, stderr = f.Run(t, "d", "cm", "react", "Welcome", "1.1", "🎉")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "🎉 added to the comment 1.1")

	code, _, stderr = f.Run(t, "d", "cm", "edit", "Welcome", "9.1", "--body", "x")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no comment 9.1 on this page")
}

func TestThreads(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	answerThreads(f)
	base := "/documents/" + welcomeID

	code, _, stderr := f.Run(t, "d", "cm", "resolve", "Welcome", "1.2")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "thread 1 of Welcome resolved", "a thread by any of its comments")
	sent(t, f, http.MethodPost, base+"/threads/"+threadID+"/resolve")

	code, _, stderr = f.Run(t, "d", "cm", "reopen", "Welcome", thread2ID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "thread 2 of Welcome reopened", "a thread by its id")
}
