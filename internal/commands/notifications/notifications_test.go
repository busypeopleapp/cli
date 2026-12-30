package notifications_test

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/notifications"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	bob      = "0199b000-0000-7000-8000-000000000601"
	gone     = "0199b000-0000-7000-8000-000000000699"
	first    = "0199c000-0000-7000-8000-000000000001"
	second   = "0199c000-0000-7000-8000-000000000002"
	third    = "0199c000-0000-7000-8000-000000000003"
	fourth   = "0199c000-0000-7000-8000-000000000004"
	fifth    = "0199c000-0000-7000-8000-000000000005"
	sixth    = "0199c000-0000-7000-8000-000000000006"
	seventh  = "0199c000-0000-7000-8000-000000000007"
	readTime = "2026-12-20T11:00:00Z"
)

func notification(id, kind string, actor any, data map[string]any, readAt any) map[string]any {
	return map[string]any{
		"id": id, "kind": kind, "actor": actor, "data": data,
		"created_at": "2026-12-20T10:00:00Z", "read_at": readAt,
	}
}

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, notifications.Command)
	f.Answer("GET /notifications", http.StatusOK, map[string]any{"list": []any{
		notification(first, "task.comment", bob, map[string]any{"reason": "mention"}, nil),
		notification(second, "document.approval", gone, map[string]any{"decision": "changes_requested"}, readTime),
		notification(third, "calendar.answer", bob, map[string]any{"answer": "declined"}, readTime),
		notification(seventh, "calendar.answer", nil, map[string]any{
			"answer": "accepted", "external": map[string]any{"email": "grace@example.com"},
		}, readTime),
		notification(fourth, "calendar.guest_waiting", nil,
			map[string]any{"guest": map[string]any{"name": "Grace"}}, nil),
		notification(fifth, "workspace.export_ready", nil, map[string]any{}, readTime),
		notification(sixth, "something.new", nil, map[string]any{}, readTime),
	}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user_id": bob, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
	}})
	return f
}

func TestList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)

	code, stdout, stderr := f.Run(t, "notifications", "list")
	require.Equal(t, exitcode.OK, code, stderr)
	for _, want := range []string{
		"Bob Martin mentioned you in a comment on a task",
		"Former member asked for changes to a page",
		"Bob Martin declined an event",
		"grace@example.com accepted an event",
		"A guest is waiting in a call",
		"Your data export is ready",
		"something.new",
	} {
		assert.Contains(t, stdout, want)
	}
	assert.Contains(t, stdout, first)

	calls := f.Calls()
	var batch testhelpers.Call
	for _, c := range calls {
		if c.Path == "/workspaces/members_batch" {
			batch = c
		}
	}
	assert.Contains(t, batch.Query, bob)
	assert.Contains(t, batch.Query, gone)

	code, stdout, stderr = f.Run(t, "inbox", "ls", "-u", "--jq", ".[0].text")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"Bob Martin mentioned you in a comment on a task\"\n", stdout)
	var last testhelpers.Call
	for _, c := range f.Calls() {
		if c.Path == "/notifications" {
			last = c
		}
	}
	assert.Contains(t, last.Query, "unread=true")

	code, _, _ = f.Run(t, "n", "ls", "extra")
	assert.Equal(t, exitcode.Usage, code)
}

func TestAssignedTasks(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	assigned := func(id string, actor any, tasks ...any) map[string]any {
		return notification(id, "task.assigned", actor, map[string]any{"project": fourth, "tasks": tasks}, readTime)
	}
	f.Answer("GET /notifications", http.StatusOK, map[string]any{"list": []any{
		assigned(first, bob, fifth), assigned(second, bob, fifth, sixth), assigned(third, nil, fifth),
	}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user_id": bob, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
	}})
	code, stdout, stderr := f.Run(t, "n", "ls", "--jq", ".[].text")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, `"Bob Martin assigned you a task"
"Bob Martin assigned you 2 tasks"
"Someone assigned you a task"
`, stdout)
}

func TestBotNotJoined(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	notJoined := func(id string, more map[string]any) map[string]any {
		data := map[string]any{"bot": bob, "name": "Acme CI", "call": fourth, "chat": fifth}
		maps.Copy(data, more)
		return notification(id, "call.bot_not_joined", nil, data, readTime)
	}
	f.Answer("GET /notifications", http.StatusOK, map[string]any{"list": []any{
		notJoined(first, nil),
		notJoined(second, map[string]any{"refused": true}),
		notJoined(third, map[string]any{
			"refused": true, "reason": map[string]any{"en_US": "No\n minutes left", "de_DE": "Keine Minuten"},
		}),
	}})
	code, stdout, stderr := f.Run(t, "n", "ls", "--jq", ".[].text")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, `"Acme CI did not join the call you invited it to"
"Acme CI refused to join the call you invited it to"
"Acme CI refused to join the call you invited it to: No minutes left"
`, stdout)
}

func TestListEmpty(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	f.Answer("GET /notifications", http.StatusOK, map[string]any{"list": []any{}})
	code, stdout, stderr := f.Run(t, "n", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, stdout, "plain mode prints no row and no header")
}

func TestCount(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	f.Answer("GET /notifications/unread_count", http.StatusOK, map[string]any{"unread": 7})

	code, stdout, stderr := f.Run(t, "n", "count")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "7\n", stdout)

	code, stdout, stderr = f.Run(t, "n", "count", "--jq", ".unread")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "7\n", stdout)
}

func TestRead(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	f.Answer("POST /notifications/read", http.StatusOK, map[string]any{"read": 2})

	code, stdout, stderr := f.Run(t, "n", "read", first, second)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout+stderr, "2 notifications marked read")
	calls := f.Calls()
	assert.Equal(t, []any{first, second}, calls[len(calls)-1].Body["ids"])

	code, _, stderr = f.Run(t, "n", "read", "--all")
	require.Equal(t, exitcode.OK, code, stderr)
	calls = f.Calls()
	assert.NotContains(t, calls[len(calls)-1].Body, "ids", "no ids marks them all")

	for _, args := range [][]string{{"n", "read"}, {"n", "read", "--all", first}, {"n", "read", "nope"}} {
		code, _, _ = f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestEmail(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	prefs := map[string]any{"mode": "daily", "daily_time": "08:00", "batched_per_day": 4}
	f.Answer("GET /notifications/email", http.StatusOK, prefs)
	f.Answer("PUT /notifications/email", http.StatusOK,
		map[string]any{"mode": "batched", "daily_time": "08:00", "batched_per_day": 6})

	code, stdout, stderr := f.Run(t, "n", "email", "get")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "daily")
	assert.Contains(t, stdout, "08:00")

	code, stdout, stderr = f.Run(t, "n", "email", "set", "--digest", "batched", "--per-day", "6")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "batched")
	calls := f.Calls()
	assert.Equal(t, map[string]any{"mode": "batched", "daily_time": "08:00", "batched_per_day": float64(6)},
		calls[len(calls)-1].Body, "the current time is kept")

	for _, args := range [][]string{
		{"n", "email", "set"},
		{"n", "email", "get", "extra"},
		{"n", "email", "set", "extra", "--digest", "off"},
		{"n", "email", "set", "--digest", "hourly"},
		{"n", "email", "set", "--at", "25:00"},
		{"n", "email", "set", "--per-day", "0"},
		{"n", "email", "set", "--per-day", "25"},
	} {
		code, _, _ = f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestEmailNotSent(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	f.Answer("GET /notifications/email", http.StatusNotImplemented,
		map[string]any{"type": "NotImplemented", "message": "no mailer"})
	code, _, stderr := f.Run(t, "n", "email", "show")
	assert.NotEqual(t, exitcode.OK, code)
	assert.Contains(t, stderr, "sends no emails")
}

func TestListReadsMembersByFifty(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	list := make([]any, 0, 60)
	for i := range 60 {
		actor := fmt.Sprintf("0199d000-0000-7000-8000-%012d", i)
		list = append(list, notification(fmt.Sprintf("0199c000-0000-7000-8000-%012d", 100+i),
			"document.updated", actor, map[string]any{}, nil))
	}
	f.Answer("GET /notifications", http.StatusOK, map[string]any{"list": list})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{}})

	code, _, stderr := f.Run(t, "n", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	var sizes []int
	for _, c := range f.Calls() {
		if c.Path == "/workspaces/members_batch" {
			sizes = append(sizes, strings.Count(c.Query, "user_id="))
		}
	}
	assert.Equal(t, []int{50, 10}, sizes, "the server reads 50 members at most")
}

func TestReminders(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	f.Answer("GET /notifications", http.StatusOK, map[string]any{"list": []any{
		notification(first, "reminder", nil, map[string]any{
			"note": "Call\x1b[2J Ada", "reminder": fifth, "excerpt": "About\nthe plan",
		}, readTime),
		notification(second, "chat.reminder", nil, map[string]any{"chat": fourth}, readTime),
	}})
	code, stdout, stderr := f.Run(t, "n", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\tReminder: Call Ada\n", "one line, without the escape sequence")
	assert.Contains(t, stdout, "\tReminder about a message\n")
	code, stdout, stderr = f.Run(t, "n", "ls", "--jq", ".[0].data.excerpt")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, `"About\nthe plan"`+"\n", stdout)
}

func TestCommentReminder(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, notifications.Command)
	f.Answer("GET /notifications", http.StatusOK, map[string]any{"list": []any{
		notification(first, "document.reminder", nil, map[string]any{
			"document": fourth, "reminder": fifth, "block": sixth, "date": "2026-12-20",
		}, readTime),
	}})
	code, stdout, stderr := f.Run(t, "n", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\tReminder about a date\n", "of a page, a comment or a description")
}
