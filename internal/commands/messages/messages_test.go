package messages_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/files"
	"busypeople.tech/cli/internal/commands/messages"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	generalID = "0199e000-0000-7000-8000-000000000001"
	secretID  = "0199e000-0000-7000-8000-000000000006"
	adaID     = testhelpers.UserID
	bobID     = testhelpers.BobID
	fileID    = "0199f100-0000-7000-8000-000000000001"
	route     = "/chats/" + generalID + "/messages"
)

// id is the id of the message number n.
func id(n int) string {
	return "0199f000-0000-7000-8000-" + strings.Repeat("0", 12-len(strconv.Itoa(n))) + strconv.Itoa(n)
}

func message(n int, body string, more map[string]any) map[string]any {
	m := map[string]any{
		"id": id(n), "chat": generalID, "seq": n, "author": adaID, "kind": "text", "body": body,
		"created_at": "2026-12-20T10:00:00Z", "via_app": nil,
	}
	maps.Copy(m, more)
	return m
}

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// signedIn is bp on a workspace whose channel general has the messages 1,
// 2, 4 and 6; 5 replies in the thread of 2.
func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, messages.Command, files.Command)
	f.Env["TZ"] = "UTC"
	chat := func(id, visibility, name string) map[string]any {
		return map[string]any{
			"id": id, "kind": "channel", "visibility": visibility, "state": "open", "name": name,
			"members_can_invite": true, "is_default": false, "last_seq": 6, "messages_count": 4, "members_count": 2,
			"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
			"membership": map[string]any{
				"user": adaID, "role": "member", "joined_at": "2026-12-01T10:00:00Z", "last_read_seq": 1,
				"notify": "all", "muted": false, "hidden": false,
			},
		}
	}
	general, secret := chat(generalID, "public", "general"), chat(secretID, "private", "secret")
	f.Instance.Handle("GET /chats/", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"list": []any{general, secret}})
	})
	list := []map[string]any{
		message(1, "", map[string]any{
			"kind": "system", "author": nil,
			"payload": map[string]any{"event": "members_added", "by": adaID, "users": []any{bobID}},
		}),
		message(2, "Hello <@"+bobID+">,\nhow is the *release*?", map[string]any{
			"created_at": "2026-12-20T11:00:00Z", "edited_at": "2026-12-20T11:05:00Z", "thread_replies_count": 1,
			"reactions": []any{map[string]any{"emoji": "🎉", "users": []any{adaID, bobID}}},
		}),
		message(4, "", map[string]any{
			"author":     bobID,
			"created_at": "2026-12-21T10:00:00Z",
			"reply_to":   id(2),
			"pinned":     true,
			"files": []any{
				map[string]any{"id": fileID, "name": "notes.pdf", "mime_type": "application/pdf", "size": 2048},
			},
		}),
		message(6, "Lunch?", map[string]any{
			"kind": "poll", "created_at": "2026-12-21T11:00:00Z",
			"poll": map[string]any{
				"anonymous": false, "closed": false, "multiple": false, "open_options": false,
				"options": []any{
					map[string]any{
						"id":    1,
						"text":  "Pizza",
						"votes": 2,
					},
					map[string]any{"id": 2, "text": "Soup", "votes": 1},
				},
			},
		}),
	}
	reply := message(5, "Fine", map[string]any{"thread_root": id(2), "created_at": "2026-12-21T10:30:00Z"})
	f.Instance.Handle("GET "+route, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		number := func(name string, none int) int {
			if n, err := strconv.Atoi(q.Get(name)); err == nil {
				return n
			}
			return none
		}
		after, before, limit := number("after", -1), number("before", 1000), number("limit", 50)
		page := []map[string]any{}
		for _, m := range list {
			if n, _ := m["seq"].(int); n > after && n < before {
				page = append(page, m)
			}
		}
		if len(page) > limit {
			if q.Has("after") {
				page = page[:limit]
			} else {
				page = page[len(page)-limit:]
			}
		}
		answer(w, map[string]any{"list": page})
	})
	f.Instance.Handle("GET "+route+"/"+id(2)+"/thread", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, map[string]any{"root": list[1], "replies": []any{reply}})
	})
	f.Instance.Handle("GET /chats/"+generalID+"/events", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("after") == "4" {
			answer(w, map[string]any{"more": true, "list": []any{
				map[string]any{"seq": 5, "type": "message.created", "data": reply},
			}})
			return
		}
		answer(w, map[string]any{"more": false, "list": []any{}})
	})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user_id": adaID, "email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace"},
		map[string]any{"user_id": bobID, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
	}})
	return f
}

// sent are the requests recorded, but those reading names.
func sent(f *testhelpers.SignedIn) []testhelpers.Call {
	var list []testhelpers.Call
	for _, c := range f.Calls() {
		if c.Path != "/workspaces/members_batch" {
			list = append(list, c)
		}
	}
	return list
}

func TestList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "msg", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 5)
	assert.Equal(t, "ID\tNUMBER\tDATE\tAUTHOR\tMESSAGE", lines[0])
	assert.Contains(t, lines[1], "\t\tAda Lovelace added Bob Martin")
	assert.Contains(t, lines[2], id(2)+"\t2\t")
	assert.Contains(t, lines[2], "\tAda Lovelace\tHello @Bob Martin, how is the *release*?")
	assert.Contains(t, lines[3], "\tBob Martin\t")
	assert.Contains(t, lines[3], "[notes.pdf]")
	assert.Contains(t, lines[4], "Lunch? [Pizza] [Soup]")

	for want, args := range map[string][]string{
		id(4) + "\n" + id(6) + "\n": {"--limit", "2"},
		id(6) + "\n":                {"--since", "2026-12-21T10:45:00Z"},
		id(2) + "\n" + id(5) + "\n": {"--thread", "2"},
	} {
		code, stdout, stderr = f.Run(t, append([]string{"-q", "msg", "ls", "general"}, args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Equal(t, want, stdout, args)
	}

	code, stdout, _ = f.Run(t, "--json", "msg", "ls", "general", "-L", "1")
	require.Equal(t, exitcode.OK, code)
	var list []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &list))
	require.Len(t, list, 1)
	assert.InDelta(t, 6, list[0]["seq"], 0)

	for want, args := range map[string][]string{
		"no message 3 in this chat": {"msg", "ls", "general", "--thread", "3"},
		"is not a date":             {"msg", "ls", "general", "--since", "someday"},
		"use --jsonl":               {"--json", "msg", "ls", "general", "-f"},
		"expected arguments":        {"msg", "ls"},
	} {
		code, _, stderr = f.Run(t, args...)
		assert.NotEqual(t, exitcode.OK, code)
		assert.Contains(t, stderr, want)
	}
}

// --follow prints the messages posted, changed and deleted after those
// listed; the chat becoming unreadable ends it.
func TestFollow(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, messages.Command)
	f.Answer("GET /chats/"+generalID, http.StatusOK, map[string]any{
		"id": generalID, "kind": "channel", "visibility": "public", "state": "open", "name": "general",
		"members_can_invite": true, "is_default": false, "last_seq": 7, "messages_count": 1, "members_count": 2,
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z", "membership": nil,
	})
	f.Answer("GET "+route, http.StatusOK, map[string]any{"list": []any{message(6, "Before", nil)}})
	f.Answer("GET "+route+"/"+id(6)+"/thread", http.StatusOK,
		map[string]any{"root": message(6, "Before", nil), "replies": []any{}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{}})
	f.Answer(
		"POST /realtime/tickets",
		http.StatusNotImplemented,
		map[string]any{"type": "NoRealtime", "message": "none"},
	)
	f.Instance.Handle("GET /chats/"+generalID+"/events", func(w http.ResponseWriter, r *http.Request) {
		event := func(n int, kind string, data map[string]any) map[string]any {
			return map[string]any{"seq": n, "type": kind, "data": data}
		}
		if r.URL.Query().Get("after") != "7" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"type": "Forbidden", "message": "not a member"}`))
			return
		}
		answer(w, map[string]any{"more": true, "list": []any{
			event(8, "message.created", message(8, "After", nil)),
			event(9, "reaction.added", map[string]any{"message": id(8), "emoji": "🎉"}),
			event(10, "message.created", message(10, "In a thread", map[string]any{"thread_root": id(6)})),
			event(11, "message.updated", message(8, "After all", map[string]any{"edited_at": "2026-12-20T10:01:00Z"})),
			event(12, "message.deleted", message(6, "", map[string]any{"deleted_at": "2026-12-20T10:02:00Z"})),
		}})
	})
	code, stdout, stderr := f.Run(t, "--jsonl", "msg", "ls", generalID, "--follow")
	assert.Equal(t, exitcode.Forbidden, code, stderr)
	var got []string
	for line := range strings.Lines(stdout) {
		var m struct {
			Seq  int    `json:"seq"`
			Body string `json:"body"`
		}
		require.NoError(t, json.Unmarshal([]byte(line), &m))
		got = append(got, strconv.Itoa(m.Seq)+" "+m.Body)
	}
	assert.Equal(t, []string{"6 Before", "8 After", "10 In a thread", "8 After all", "6 "}, got)

	code, stdout, _ = f.Run(t, "-q", "msg", "ls", generalID, "--thread", id(6), "--follow")
	assert.Equal(t, exitcode.Forbidden, code)
	assert.Equal(t, id(6)+"\n"+id(10)+"\n"+id(6)+"\n", stdout, "only the thread")

	code, stdout, _ = f.Run(t, "msg", "ls", generalID, "--follow")
	assert.Equal(t, exitcode.Forbidden, code)
	assert.Equal(t, 1, strings.Count(stdout, "NUMBER"), "one header")
	assert.Contains(t, stdout, "\tdeleted\n")
}

func TestSend(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST "+route, http.StatusCreated, message(7, "Hi", nil))
	f.Answer("POST /files", http.StatusCreated, map[string]any{
		"id": fileID, "name": "a, b.txt", "mime_type": "text/plain", "size": 3, "status": "pending",
		"created_at": "2026-12-20T10:00:00Z",
	})
	f.Answer("PUT /files/"+fileID+"/content", http.StatusOK, map[string]any{
		"id": fileID, "name": "a, b.txt", "mime_type": "text/plain", "size": 3, "status": "ready",
		"created_at": "2026-12-20T10:00:00Z",
	})
	last := func() testhelpers.Call {
		calls := sent(f)
		return calls[len(calls)-1]
	}

	code, _, stderr := f.Run(t, "msg", "send", "general", "Hi", "@bob@example.com,", "see `@bob@example.com`")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "message 7 sent to #general")
	body := last().Body
	assert.Equal(t, "Hi <@"+bobID+">, see `@bob@example.com`", body["body"])
	made, err := uuid.Parse(body["id"].(string)) //nolint:forcetypeassert // The test fails either way.
	require.NoError(t, err)
	assert.Equal(t, uuid.Version(7), made.Version())

	// Piped, in a thread named by one of its replies, quoting a message.
	f.Sys.Stdin = "ok\n\nall green\n"
	code, _, stderr = f.Run(t, "msg", "send", "general", "--thread", "5", "--reply-to", "4")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "ok\n\nall green", last().Body["body"])
	assert.Equal(t, id(2), last().Body["thread_root"])
	assert.Equal(t, id(4), last().Body["reply_to"])

	// Files alone don't wait for stdin; a comma is part of a name.
	path := filepath.Join(t.TempDir(), "a, b.txt")
	require.NoError(t, os.WriteFile(path, []byte("abc"), 0o600))
	code, _, stderr = f.Run(t, "msg", "send", "general", "--attach", path)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, last().Body["body"])
	assert.Equal(t, []any{fileID}, last().Body["files"])
	calls := sent(f)
	assert.Equal(t, generalID, calls[len(calls)-3].Body["chat"], "the file is the chat's")

	n := len(sent(f))
	f.Sys.Stdin = ""
	for want, args := range map[string][]string{
		"the message is empty":  {"general"},
		"give the text once":    {"general", "Hi", "--body", "Hi"},
		"bp e2ee setup":         {"secret", "Hi"},
		"can't read":            {"general", "Hi", "--attach", path + ".missing"},
		"no message 3 in this ": {"general", "Hi", "--thread", "3"},
	} {
		code, _, stderr = f.Run(t, append([]string{"msg", "send"}, args...)...)
		assert.NotEqual(t, exitcode.OK, code)
		assert.Contains(t, stderr, want)
	}
	assert.Len(t, sent(f), n, "nothing sent")
}

// The files of a message the server refuses are deleted.
func TestSendRefused(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	file := map[string]any{
		"id": fileID, "name": "a.txt", "mime_type": "text/plain", "size": 3, "status": "ready",
		"created_at": "2026-12-20T10:00:00Z",
	}
	f.Answer("POST /files", http.StatusCreated, file)
	f.Answer("PUT /files/"+fileID+"/content", http.StatusOK, file)
	f.Answer("DELETE /files/"+fileID, http.StatusNoContent, nil)
	f.Answer("POST "+route, http.StatusForbidden, map[string]any{"type": "Forbidden", "message": "archived"})
	path := filepath.Join(t.TempDir(), "a.txt")
	require.NoError(t, os.WriteFile(path, []byte("abc"), 0o600))
	code, _, stderr := f.Run(t, "msg", "send", "general", "Hi", "-a", path)
	assert.Equal(t, exitcode.Forbidden, code)
	assert.Contains(t, stderr, "archived")
	calls := sent(f)
	assert.Equal(t, http.MethodDelete, calls[len(calls)-1].Method)
}

func TestEdit(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET "+route+"/"+id(2)+"/edits", http.StatusOK, map[string]any{
		"message": message(2, "Hello", map[string]any{"edited_at": "2026-12-20T11:05:00Z"}),
		"edits": []any{map[string]any{
			"version": 1, "body": "Helo", "edited_by": adaID, "edited_at": "2026-12-20T11:05:00Z",
		}},
	})
	f.Answer("PATCH "+route+"/"+id(2), http.StatusOK, message(2, "Hello there", nil))
	code, _, stderr := f.Run(t, "msg", "edit", "general", "2", "Hello", "there")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "message 2 changed")
	calls := sent(f)
	assert.Equal(t, map[string]any{"body": "Hello there"}, calls[len(calls)-1].Body)

	n := len(calls)
	code, _, stderr = f.Run(t, "msg", "edit", "general", id(2), "Hello")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "unchanged")
	assert.Len(t, sent(f), n+1, "read, not written")

	code, stdout, stderr := f.Run(t, "msg", "history", "general", "2")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Hello\n")
	assert.Contains(t, stdout, "Version 1, until ")
	assert.Contains(t, stdout, "Helo\n")
}

func TestActions(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	one := route + "/" + id(4)
	for _, pattern := range []string{
		"DELETE " + one, "PUT " + one + "/pin", "DELETE " + one + "/pin",
		"PUT " + one + "/reactions/{emoji}", "DELETE " + one + "/reactions/{emoji}",
	} {
		f.Answer(pattern, http.StatusNoContent, nil)
	}
	for _, c := range []struct {
		args         []string
		method, path string
		said         string
	}{
		{[]string{"react", "general", "4", "🎉"}, http.MethodPut, one + "/reactions/🎉", "🎉 added to the message 4"},
		{[]string{"unreact", "general", "4", ":party:"}, http.MethodDelete, one + "/reactions/:party:", "taken back"},
		{[]string{"pin", "general", "4"}, http.MethodPut, one + "/pin", "message 4 pinned"},
		{[]string{"unpin", "general", id(4)}, http.MethodDelete, one + "/pin", "unpinned"},
		{[]string{"rm", "general", "4", "--yes"}, http.MethodDelete, one, "message 4 deleted"},
	} {
		code, _, stderr := f.Run(t, append([]string{"msg"}, c.args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Contains(t, stderr, c.said)
		calls := sent(f)
		assert.Equal(t, c.method, calls[len(calls)-1].Method)
		assert.Equal(t, c.path, calls[len(calls)-1].Path)
	}
	n := len(sent(f))
	code, _, _ := f.Run(t, "msg", "rm", "general", "4")
	assert.Equal(t, exitcode.Usage, code, "not without --yes")
	code, _, _ = f.Run(t, "msg", "react", "general", "4")
	assert.Equal(t, exitcode.Usage, code)
	assert.Len(t, sent(f), n)
}

func TestPinsAndSearch(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /chats/"+generalID+"/pins", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"message": message(4, "The plan", nil), "pinned_by": bobID, "pinned_at": "2026-12-21T10:00:00Z"},
	}})
	code, stdout, stderr := f.Run(t, "msg", "pins", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "\tAda Lovelace\tThe plan\n")
	code, stdout, stderr = f.Run(t, "--json", "msg", "pins", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	var pins []struct {
		PinnedBy string         `json:"pinned_by"`
		Message  map[string]any `json:"message"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &pins))
	require.Len(t, pins, 1)
	assert.Equal(t, bobID, pins[0].PinnedBy)
	assert.Equal(t, "The plan", pins[0].Message["body"])

	f.Answer("GET /chats/search", http.StatusOK, map[string]any{"more": false, "list": []any{
		message(2, "The release", map[string]any{"chat_name": "general", "chat_kind": "channel"}),
	}})
	code, stdout, stderr = f.Run(t, "msg", "search", "the", "rel", "--chat", "general", "--from", "bob@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, id(2)+"\t2\t#general\t")
	calls := sent(f)
	query := ""
	for _, c := range calls {
		if c.Path == "/chats/search" {
			query = c.Query
		}
	}
	assert.Contains(t, query, "q=the%20rel")
	assert.Contains(t, query, "chat="+generalID)
	assert.Contains(t, query, "author="+bobID)
	code, _, stderr = f.Run(t, "msg", "search", "x", "--chat", "secret")
	assert.NotEqual(t, exitcode.OK, code)
	assert.Contains(t, stderr, "can't be searched")
}

// bp files ls --chat lists the files its messages have.
func TestChatFiles(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /files/"+fileID, http.StatusOK, map[string]any{
		"id": fileID, "name": "notes.pdf", "mime_type": "application/pdf", "size": 2048, "status": "ready",
		"created_at": "2026-12-21T10:00:00Z",
	})
	code, stdout, stderr := f.Run(t, "f", "ls", "--chat", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, fileID+"\tnotes.pdf\t")
	code, _, _ = f.Run(t, "f", "ls", "--chat", "general", "--type", "pdf")
	assert.Equal(t, exitcode.Usage, code)
	code, _, stderr = f.Run(t, "f", "ls", "--chat", "secret")
	assert.NotEqual(t, exitcode.OK, code)
	assert.Contains(t, stderr, "bp e2ee setup")
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, _ := f.Run(t, "msg", "edit", "general", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "2:Ada Lovelace: Hello @Bob Martin, how is")
	assert.NotContains(t, stdout, "added Bob")
}
