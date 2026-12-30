package reminders_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/reminders"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	bob      = "0199b000-0000-7000-8000-000000000601"
	page     = "0199e000-0000-7000-8000-000000000001"
	chat     = "0199e000-0000-7000-8000-000000000002"
	reminder = "0199e000-0000-7000-8000-000000000010"
	other    = "0199e000-0000-7000-8000-000000000011"
)

func item(id, source string, extra map[string]any) map[string]any {
	r := map[string]any{
		"id": id, "user": bob, "date": "2030-01-02", "time": nil, "zone": nil, "source": source,
		"done": false, "disabled": false, "sent": false, "due_at": "2030-01-02T08:00:00Z",
		"document": nil, "document_name": nil, "chat": nil, "chat_name": nil, "note": nil,
	}
	maps.Copy(r, extra)
	return r
}

func TestList(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, reminders.Command)
	f.Answer("GET /documents/reminders", http.StatusPartialContent, map[string]any{"list": []any{
		item(reminder, "mention", map[string]any{"document": page, "document_name": "Release plan"}),
		item(other, "chat", map[string]any{
			"chat": chat, "chat_name": "general", "time": "09:30", "due_at": "2020-01-02T08:30:00Z",
		}),
		item(page, "note", map[string]any{"note": "Call Ada", "done": true}),
		item(chat, "todo", map[string]any{"document": page, "document_name": "", "disabled": true}),
	}})

	code, stdout, stderr := f.Run(t, "reminders", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, reminder+"\t2030-01-02\tRelease plan\tpage\tupcoming")
	assert.Contains(t, stdout, "\t#general\tchat\toverdue", "a 206 the spec doesn't declare is read too")
	assert.Contains(t, stdout, "\tCall Ada\tnote\tdone")
	assert.Contains(t, stdout, "\tUntitled page\tto-do\toff")

	code, _, stderr = f.Run(t, "rem", "ls", "--state", "overdue")
	require.Equal(t, exitcode.OK, code, stderr)
	calls := f.Calls()
	assert.Contains(t, calls[len(calls)-1].Query, "state=overdue")

	code, _, _ = f.Run(t, "rem", "ls", "--state", "soon")
	assert.Equal(t, exitcode.Usage, code)
}

func TestCountAndOthers(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, reminders.Command)
	f.Answer("GET /documents/reminders/count", http.StatusOK, map[string]any{"count": 3})
	f.Answer("GET /documents/reminders/others", http.StatusOK, map[string]any{"list": []any{
		item(reminder, "chat", map[string]any{"chat": chat, "chat_name": "general", "note": "Review"}),
	}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user_id": bob, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
	}})

	code, stdout, stderr := f.Run(t, "rem", "count", "--state", "upcoming")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "3\n", stdout)
	calls := f.Calls()
	assert.Contains(t, calls[len(calls)-1].Query, "state=upcoming")

	code, stdout, stderr = f.Run(t, "rem", "others")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, reminder+"\tBob Martin\t2030-01-02\tReview\tupcoming")
}

func TestAdd(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, reminders.Command)
	f.Env["TZ"] = "Europe/Paris"
	f.Answer("POST /documents/reminders", http.StatusCreated,
		item(reminder, "note", map[string]any{"note": "Call Ada"}))

	code, stdout, stderr := f.Run(t, "rem", "add", "tomorrow 9:30", "Call", "Ada", "--for", "bob@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout+stderr, "Reminder set for 2030-01-02")
	paris, err := time.LoadLocation("Europe/Paris")
	require.NoError(t, err)
	calls := f.Calls()
	body := calls[len(calls)-1].Body
	assert.Equal(t, time.Now().In(paris).AddDate(0, 0, 1).Format(time.DateOnly), body["date"])
	assert.Equal(t, "09:30", body["time"])
	assert.Equal(t, "Europe/Paris", body["zone"])
	assert.Equal(t, "Call Ada", body["note"])
	assert.Equal(t, bob, body["for"])
	assert.Empty(t, body["description"])
	assert.Contains(t, body, "description", "always sent: the server splits a long note without it")

	code, _, stderr = f.Run(t, "rem", "add", "friday", "--chat", chat, "--tz", "UTC")
	require.Equal(t, exitcode.OK, code, stderr)
	calls = f.Calls()
	body = calls[len(calls)-1].Body
	assert.Equal(t, chat, body["chat"])
	assert.Equal(t, "UTC", body["zone"])
	assert.NotContains(t, body, "time", "a day alone reminds at 9:00")
	assert.NotContains(t, body, "note")

	for _, args := range [][]string{
		{"rem", "add"},
		{"rem", "add", "tomorrow"},
		{"rem", "add", "someday", "note"},
		{"rem", "add", "2020-01-01", "note"},
		{"rem", "add", "tomorrow", "note", "--tz", "Mars/Olympus"},
		{"rem", "add", "tomorrow", "note", "--message", chat},
	} {
		code, _, _ = f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code, args)
	}

	f.Answer("GET /chats/", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": chat, "kind": "channel", "visibility": "public", "name": "general",
	}}})
	f.Answer("GET /chats/directory", http.StatusOK, map[string]any{"list": []any{}})
	code, _, stderr = f.Run(t, "rem", "add", "tomorrow", "--chat", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	calls = f.Calls()
	assert.Equal(t, chat, calls[len(calls)-1].Body["chat"], "a chat by its name")
	f.Answer("GET /chats/"+chat+"/messages", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": other, "chat": chat, "seq": 42, "kind": "text", "body": "Hi", "created_at": "2026-12-20T10:00:00Z",
	}}})
	for _, ref := range []string{"42", other} {
		code, _, stderr = f.Run(t, "rem", "add", "tomorrow", "--chat", "general", "--message", ref)
		require.Equal(t, exitcode.OK, code, stderr)
		calls = f.Calls()
		assert.Equal(t, other, calls[len(calls)-1].Body["message"], ref)
	}
	code, _, _ = f.Run(t, "rem", "add", "tomorrow", "--chat", "nope")
	assert.Equal(t, exitcode.NotFound, code)
}

func TestDoneOffCancel(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, reminders.Command)
	f.Answer(
		"PATCH /documents/reminders/"+reminder,
		http.StatusOK,
		item(reminder, "note", map[string]any{"done": true}),
	)
	f.Answer("PATCH /documents/reminders/"+other, http.StatusConflict,
		map[string]any{"type": "Conflict", "message": "sent"})
	f.Answer("DELETE /documents/reminders/"+reminder, http.StatusNoContent, nil)
	f.Answer("DELETE /documents/reminders/"+other, http.StatusNotFound,
		map[string]any{"type": "NotFound", "message": "no"})

	code, stdout, stderr := f.Run(t, "rem", "done", reminder)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout+stderr, "done")
	calls := f.Calls()
	assert.Equal(t, map[string]any{"done": true}, calls[len(calls)-1].Body)

	code, _, stderr = f.Run(t, "rem", "off", reminder, "--undo")
	require.Equal(t, exitcode.OK, code, stderr)
	calls = f.Calls()
	assert.Equal(t, map[string]any{"disabled": false}, calls[len(calls)-1].Body)

	code, _, stderr = f.Run(t, "rem", "off", other)
	assert.NotEqual(t, exitcode.OK, code)
	assert.Contains(t, stderr, "already sent")

	code, stdout, stderr = f.Run(t, "rem", "cancel", reminder)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout+stderr, "Reminder cancelled")

	code, _, stderr = f.Run(t, "rem", "cancel", other)
	assert.NotEqual(t, exitcode.OK, code)
	assert.Contains(t, stderr, "bp rem others")

	for _, args := range [][]string{{"rem", "done"}, {"rem", "done", "nope"}, {"rem", "cancel", reminder, other}} {
		code, _, _ = f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestSeveralStates(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, reminders.Command)
	f.Instance.Handle("GET /documents/reminders", func(w http.ResponseWriter, r *http.Request) {
		later := item(reminder, "note", map[string]any{"note": "Later", "due_at": "2030-01-03T08:00:00Z"})
		sooner := item(other, "note", map[string]any{"note": "Sooner", "due_at": "2020-01-01T08:00:00Z"})
		list := []any{later}
		switch r.URL.Query().Get("state") {
		case "overdue":
			list = []any{sooner}
		case "sent":
			list = []any{sooner, later}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"list": list})
	})
	f.Instance.Handle("GET /documents/reminders/count", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"count": len(r.URL.Query().Get("state"))})
	})

	code, stdout, stderr := f.Run(t, "reminders", "--state", "upcoming", "--state", "overdue")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Regexp(t, `(?s)Sooner.*Later`, stdout, "merged by when they are due")

	code, stdout, stderr = f.Run(t, "rem", "ls", "--state", "overdue,sent", "--jq", "length")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "2\n", stdout, "each reminder once")

	code, stdout, stderr = f.Run(t, "rem", "count", "--state", "overdue,upcoming")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "15\n", stdout, "a count per state, added: len(overdue)+len(upcoming)")

	code, stdout, stderr = f.Run(t, "rem", "count", "--state", "overdue", "--state", "sent")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "2\n", stdout, "overlapping states are counted from the lists")

	code, _, _ = f.Run(t, "rem", "--state", "overdue,later")
	assert.Equal(t, exitcode.Usage, code)
}
