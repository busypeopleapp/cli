package search_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/search"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	bob     = "0199b000-0000-7000-8000-000000000601"
	carol   = "0199b000-0000-7000-8000-000000000602"
	gone    = "0199b000-0000-7000-8000-000000000603"
	project = "0199b000-0000-7000-8000-000000000101"
	pageID  = "0199e000-0000-7000-8000-000000000001"
	chatID  = "0199e000-0000-7000-8000-000000000002"
	now     = "2026-12-20T10:00:00Z"
)

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, search.Command)
	f.Answer("GET /projects/tasks/search", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"id": pageID, "number": 124, "name": "Ship the cart", "completed_at": nil,
			"project":    map[string]any{"id": project, "name": "Store", "slug": "store"},
			"excerpt":    "pay with the \u0002cart\u0003 [link](https:x",
			"created_at": now, "updated_at": now, "position": 0, "comments_count": 0,
		},
	}})
	f.Answer("GET /documents/search", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"id": pageID, "name": "Cart design", "profile": "page", "excerpt": "the \u0002cart\u0003 flow",
			"access": "edit", "restricted": false, "score": 1, "created_at": now, "updated_at": now,
		},
		map[string]any{
			"id": chatID, "name": "", "profile": "comment", "excerpt": "a comment",
			"access": "view", "restricted": false, "score": 0.5, "created_at": now, "updated_at": now,
		},
	}})
	f.Answer("GET /chats/search", http.StatusOK, map[string]any{"more": false, "list": []any{
		map[string]any{
			"id":         pageID,
			"chat":       chatID,
			"chat_kind":  "channel",
			"chat_name":  "general",
			"seq":        1,
			"author":     bob,
			"kind":       "text",
			"body":       "<@" + carol + "> the \u0002cart\u0003 is ready, <@" + gone + ">\nsecond line",
			"created_at": now,
		},
		map[string]any{
			"id": chatID, "chat": chatID, "chat_kind": "channel", "seq": 2, "kind": "encrypted",
			"created_at": now,
		},
	}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user_id": bob, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
		map[string]any{"user_id": carol, "email": "carol@example.com", "first_name": "Carol", "last_name": "Petit"},
	}})
	return f
}

func TestSearch(t *testing.T) {
	t.Parallel()
	f := signedIn(t)

	code, stdout, stderr := f.Run(t, "search", "the", "cart")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "# Search: the cart\n")
	assert.Contains(
		t,
		stdout,
		"## 1 task\n\n- #124 Ship the cart · store\n  pay with the **cart** \\[link\\]\\(https:x\n",
	)
	assert.Contains(t, stdout, "## 1 page\n\n- Cart design · `"+pageID+"`\n  the **cart** flow\n",
		"comments and descriptions are left out")
	assert.Contains(t, stdout, "## 2 messages\n\n- #general · Bob Martin · ")
	assert.Contains(t, stdout, "  @Carol Petit the **cart** is ready, @"+gone+"\n", "names for the ids of mentions")
	assert.Contains(t, stdout, "(encrypted)")
	for _, c := range f.Calls() {
		if c.Path == "/projects/tasks/search" || c.Path == "/chats/search" {
			assert.Contains(t, c.Query, "q=the%20cart")
		}
	}

	code, stdout, stderr = f.Run(
		t,
		"s",
		"cart",
		"--in",
		"tasks",
		"--open",
		"--jq",
		"(keys | join(\",\")), .tasks[0].number",
	)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"tasks\"\n124\n", stdout)
	calls := f.Calls()
	assert.Contains(t, calls[len(calls)-1].Query, "open=true")

	code, _, stderr = f.Run(t, "s", "cart", "--in", "docs,messages", "-L", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	var chats testhelpers.Call
	for _, c := range f.Calls() {
		if c.Path == "/chats/search" {
			chats = c
		}
	}
	assert.Contains(t, chats.Query, "limit=1")

	for _, args := range [][]string{{"s"}, {"s", "cart", "--in", "files"}} {
		code, _, _ = f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

// The excerpts of tasks and pages name what they mention.
func TestSearchNamesExcerpts(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, search.Command)
	f.Answer("GET /documents/search", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"id": pageID, "name": "Cart design", "profile": "page",
			"excerpt": "Ask [@member](member:" + carol + ") for the \u0002cart\u0003 [@member](member:0199b000",
			"access":  "edit", "restricted": false, "score": 1, "created_at": now, "updated_at": now,
		},
	}})
	f.Answer("POST /documents/resolve", http.StatusOK, map[string]any{
		"members": map[string]any{carol: map[string]any{"first_name": "Carol", "last_name": "Petit"}},
	})

	code, stdout, stderr := f.Run(t, "search", "cart", "--in", "docs")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "  Ask @Carol Petit for the **cart** @…\n")

	asked := len(f.Calls())
	code, stdout, stderr = f.Run(t, "--json", "search", "cart", "--in", "docs")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "(member:"+carol+")", "JSON keeps the excerpt")
	for _, c := range f.Calls()[asked:] {
		assert.NotEqual(t, "/documents/resolve", c.Path)
	}
}
