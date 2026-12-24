package poll_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/poll"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	generalID = "0199e000-0000-7000-8000-000000000001"
	secretID  = "0199e000-0000-7000-8000-000000000002"
	lunchID   = "0199f000-0000-7000-8000-000000000003" // Number 3, one choice.
	daysID    = "0199f000-0000-7000-8000-000000000005" // Number 5, several, in the thread of 3.
	oldID     = "0199f000-0000-7000-8000-000000000006" // Number 6, closed.
	textID    = "0199f000-0000-7000-8000-000000000007" // Number 7, no poll.
	route     = "/chats/" + generalID + "/messages"
)

func message(id string, n int, body string, poll map[string]any) map[string]any {
	m := map[string]any{
		"id": id, "chat": generalID, "seq": n, "author": testhelpers.BobID, "kind": "text", "body": body,
		"created_at": "2026-12-20T10:00:00Z", "via_app": nil, "thread_root": nil,
	}
	if poll != nil {
		m["kind"] = "poll"
		m["poll"] = map[string]any{
			"anonymous": false, "closed": false, "multiple": false, "open_options": false, "options": []any{},
		}
		maps.Copy(m["poll"].(map[string]any), poll) //nolint:forcetypeassert // Just made.
	}
	return m
}

func option(text string, voters ...any) any {
	return map[string]any{"text": text, "votes": len(voters), "voters": voters}
}

// signedIn is bp on a workspace whose channel general has the polls above.
func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, poll.Command)
	f.Env["TZ"] = "UTC"
	chat := func(id, visibility, name string) map[string]any {
		return map[string]any{
			"id": id, "kind": "channel", "visibility": visibility, "state": "open", "name": name,
			"members_can_invite": true, "is_default": false, "last_seq": 7, "messages_count": 4, "members_count": 2,
			"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z", "membership": nil,
		}
	}
	f.Answer("GET /chats/", http.StatusOK, map[string]any{"list": []any{
		chat(generalID, "public", "general"), chat(secretID, "private", "secret"),
	}})
	lunch := message(lunchID, 3, "Lunch, <@"+testhelpers.UserID+">?", map[string]any{
		"closes_at": "2999-01-02T10:00:00Z", "my_votes": []any{0},
		"options": []any{option("Pizza", testhelpers.UserID, testhelpers.BobID), option("5"), option("Soup, *hot*")},
	})
	days := message(daysID, 5, "Which days?", map[string]any{
		"multiple": true, "open_options": true, "options": []any{option("Monday"), option("Friday")},
	})
	days["thread_root"] = lunchID
	old := message(oldID, 6, "Old?", map[string]any{
		"closed": true, "anonymous": true, "options": []any{map[string]any{"text": "Yes", "votes": 1}, option("No")},
	})
	text := message(textID, 7, "Hello", nil)
	list := []map[string]any{lunch, old, text}
	f.Instance.Handle("GET "+route, func(w http.ResponseWriter, r *http.Request) {
		page := []any{}
		for _, m := range list {
			if after := r.URL.Query().
				Get("after"); after == "" ||
				after == map[any]string{3: "2", 6: "5", 7: "6"}[m["seq"]] {
				page = append(page, m)
			}
		}
		answer(w, map[string]any{"list": page})
	})
	f.Instance.Handle("GET "+route+"/{id}/thread", func(w http.ResponseWriter, r *http.Request) {
		for _, m := range list {
			if m["id"] == r.PathValue("id") {
				answer(w, map[string]any{"root": m, "replies": []any{days}})
			}
		}
	})
	f.Answer("GET /chats/"+generalID+"/events", http.StatusOK, map[string]any{"more": false, "list": []any{
		map[string]any{"seq": 5, "type": "message.created", "data": days},
	}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"user_id": testhelpers.UserID, "email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace",
		},
		map[string]any{
			"user_id": testhelpers.BobID, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin",
		},
	}})
	return f
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// changes are the requests that change something.
func changes(f *testhelpers.SignedIn) []testhelpers.Call {
	var list []testhelpers.Call
	for _, c := range f.Calls() {
		if c.Method != http.MethodGet && strings.HasPrefix(c.Path, route) {
			list = append(list, c)
		}
	}
	return list
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "poll", "show", "general", "3")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Lunch, @Ada Lovelace?")
	assert.Contains(
		t,
		stdout,
		"1. Pizza: 2 votes ✓ (Ada Lovelace, Bob Martin)\n2. 5: 0 votes\n3. Soup, \\*hot\\*: 0 votes",
	)
	assert.Contains(t, stdout, "*closes 2999-01-02")

	code, stdout, _ = f.Run(t, "poll", "show", "general", oldID)
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "1. Yes: 1 vote\n")
	assert.Contains(t, stdout, "*anonymous · closed*")

	code, stdout, _ = f.Run(t, "--json", "poll", "show", "general", "5")
	require.Equal(t, exitcode.OK, code)
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &m))
	assert.Equal(t, daysID, m["id"], "a reply, found in its thread")
}

func TestVote(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	for _, poll := range []string{lunchID, daysID} {
		f.Answer("PUT "+route+"/"+poll+"/votes", http.StatusNoContent, nil)
		f.Answer("DELETE "+route+"/"+poll+"/votes", http.StatusNoContent, nil)
	}
	for _, tc := range []struct {
		args []string
		want []any
		said string
	}{
		{[]string{"3", "pizza"}, []any{0.0}, "voted on the poll 3: Pizza"},
		{[]string{"3", "3"}, []any{2.0}, "Soup"},
		{[]string{"3", "5"}, []any{1.0}, "the text of an option goes before its number"},
		{[]string{"5", "friday", "1", "2"}, []any{1.0, 0.0}, "Friday, Monday"},
	} {
		code, _, stderr := f.Run(t, append([]string{"poll", "vote", "general"}, tc.args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		calls := changes(f)
		assert.Equal(t, tc.want, calls[len(calls)-1].Body["options"], tc.args)
		if tc.args[1] != "5" {
			assert.Contains(t, stderr, tc.said)
		}
	}
	code, _, stderr := f.Run(t, "poll", "retract", "general", "3")
	require.Equal(t, exitcode.OK, code, stderr)
	calls := changes(f)
	assert.Equal(t, http.MethodDelete, calls[len(calls)-1].Method)

	for want, args := range map[string][]string{
		"this poll takes one choice":     {"vote", "general", "3", "1", "2"},
		"no option Thai in this poll":    {"vote", "general", "3", "Thai"},
		"no option 4 in this poll":       {"vote", "general", "3", "4"},
		"expected arguments":             {"vote", "general", "3"},
		"the poll 6 of #general is clos": {"vote", "general", "6", "1"},
		"is not a poll":                  {"vote", "general", "7", "1"},
		"no message 4 in this chat":      {"retract", "general", "4"},
	} {
		code, _, stderr = f.Run(t, append([]string{"poll"}, args...)...)
		assert.NotEqual(t, exitcode.OK, code)
		assert.Contains(t, stderr, want)
	}
	assert.Len(t, changes(f), len(calls), "nothing sent")
}

func TestCreate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST "+route, http.StatusCreated, message(lunchID, 8, "Lunch?", map[string]any{}))
	before := time.Now()
	code, _, stderr := f.Run(t, "poll", "create", "general", "Lunch,", "@ada@example.com?",
		"-o", " Pizza, or pasta ", "-o", "Soup", "--multiple", "--open-options", "--closes", "in 2h", "--thread", "5")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "poll 8 created in #general")
	body := changes(f)[0].Body
	assert.Equal(t, "Lunch, <@"+testhelpers.UserID+">?", body["body"])
	assert.Equal(t, lunchID, body["thread_root"], "the thread of the reply")
	sent, _ := body["poll"].(map[string]any)
	assert.Equal(t, []any{"Pizza, or pasta", "Soup"}, sent["options"])
	assert.Equal(t, []any{true, false, true}, []any{sent["multiple"], sent["anonymous"], sent["open_options"]})
	closes, err := time.Parse(time.RFC3339, sent["closes_at"].(string)) //nolint:forcetypeassert // Fails either way.
	require.NoError(t, err)
	assert.WithinDuration(t, before.Add(2*time.Hour), closes, time.Minute)

	code, _, stderr = f.Run(t, "poll", "new", "general", "Today?", "-o", "Yes", "-o", "No", "--closes", "today")
	require.Equal(t, exitcode.OK, code, stderr, "until the end of the day")

	for want, args := range map[string][]string{
		"a poll takes 2 to 20 options": {"general", "Lunch?", "-o", "Pizza"},
		"is there twice":               {"general", "Lunch?", "-o", "Pizza", "-o", "Pizza"},
		"200 characters at most":       {"general", "Lunch?", "-o", strings.Repeat("a", 201), "-o", "Pizza"},
		"is not a time":                {"general", "Lunch?", "-o", "a", "-o", "b", "--closes", "someday"},
		"is past":                      {"general", "Lunch?", "-o", "a", "-o", "b", "--closes", "2020-01-01"},
		"end-to-end encrypted":         {"secret", "Lunch?", "-o", "a", "-o", "b"},
		"expected arguments":           {"general", "-o", "a", "-o", "b"},
	} {
		code, _, stderr = f.Run(t, append([]string{"poll", "create"}, args...)...)
		assert.NotEqual(t, exitcode.OK, code)
		assert.Contains(t, stderr, want)
	}
	assert.Len(t, changes(f), 2, "nothing more sent")
}

func TestAddOptionAndClose(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST "+route+"/"+daysID+"/options", http.StatusCreated, map[string]any{"index": 2, "text": "Any day"})
	f.Answer("POST "+route+"/"+lunchID+"/close", http.StatusNoContent, nil)

	code, _, stderr := f.Run(t, "poll", "add-option", "general", "5", "Any", "day")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "option 3 added to the poll 5: Any day")
	assert.Equal(t, "Any day", changes(f)[0].Body["text"])
	code, _, stderr = f.Run(t, "poll", "add", "general", "3", "Thai")
	assert.NotEqual(t, exitcode.OK, code)
	assert.Contains(t, stderr, "doesn't let others add options")

	code, _, stderr = f.Run(t, "poll", "close", "general", "3")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "--yes")
	assert.Len(t, changes(f), 1)
	code, _, stderr = f.Run(t, "--yes", "poll", "close", "general", "3")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "poll 3 closed")
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	complete := func(args ...string) string {
		_, stdout, _ := f.Run(t, append(args, "--generate-shell-completion")...)
		return stdout
	}
	polls := complete("poll", "vote", "general")
	assert.Contains(t, polls, "Lunch, @Ada Lovelace?")
	assert.NotContains(t, polls, "Old?", "closed")
	assert.NotContains(t, polls, "Hello")
	assert.Contains(t, complete("poll", "show", "general"), "Old?")
	options := complete("poll", "vote", "general", "3")
	assert.Contains(t, options, "Pizza")
	assert.Contains(t, options, "Soup")
}
