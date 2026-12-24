package chats_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/chats"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	generalID = "0199e000-0000-7000-8000-000000000001"
	directID  = "0199e000-0000-7000-8000-000000000002"
	groupID   = "0199e000-0000-7000-8000-000000000003"
	topicID   = "0199e000-0000-7000-8000-000000000004"
	launchID  = "0199e000-0000-7000-8000-000000000005"
	secretID  = "0199e000-0000-7000-8000-000000000006"
	// Members of the seeded workspace.
	adaID     = "0199a000-0000-7000-8000-0000000000aa"
	bobID     = testhelpers.BobID
	messageID = "0199f000-0000-7000-8000-000000000003"
)

func chat(id, kind, visibility, name string, more map[string]any) map[string]any {
	c := map[string]any{
		"id": id, "kind": kind, "visibility": visibility, "state": "open", "name": name,
		"members_can_invite": true, "is_default": false, "last_seq": 42, "messages_count": 40, "members_count": 3,
		"last_message_at": "2026-12-20T10:00:00Z",
		"created_at":      "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
		"membership": map[string]any{
			"user": bobID, "role": "member", "joined_at": "2026-12-01T10:00:00Z", "last_read_seq": 40,
			"notify": "all", "muted": false, "hidden": false,
		},
	}
	maps.Copy(c, more)
	return c
}

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, chats.Command)
	f.Env["TZ"] = "UTC"
	mine := []any{
		chat(generalID, "channel", "public", "general", map[string]any{"description": "Everyone"}),
		chat(directID, "direct", "private", "", map[string]any{"peer": adaID, "members_count": 2}),
		chat(groupID, "group", "private", "", nil),
		chat(topicID, "topic", "closed", "Ship the cart", map[string]any{"subject_number": 124}),
		chat(secretID, "channel", "private", "secret", nil),
	}
	for _, c := range mine {
		one, _ := c.(map[string]any)
		id, _ := one["id"].(string)
		f.Answer("GET /chats/"+id, http.StatusOK, one)
	}
	f.Answer("GET /chats/"+launchID, http.StatusOK,
		chat(launchID, "channel", "public", "launch", map[string]any{"membership": nil}))
	f.Instance.Handle("GET /chats/", func(w http.ResponseWriter, r *http.Request) {
		list := []any{}
		for _, c := range mine {
			one, _ := c.(map[string]any)
			if kind := r.URL.Query().Get("kind"); kind == "" || kind == one["kind"] {
				list = append(list, c)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"list": list})
	})
	f.Instance.Handle("GET /chats/sync", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"list": []any{
			map[string]any{
				"chat":          generalID,
				"last_seq":      42,
				"last_read_seq": 40,
				"unread":        2,
				"mentions":      1,
				"threads":       0,
			},
			map[string]any{
				"chat":          directID,
				"last_seq":      42,
				"last_read_seq": 42,
				"unread":        0,
				"mentions":      0,
				"threads":       0,
			},
		}})
	})
	f.Answer("GET /chats/directory", http.StatusOK, map[string]any{"list": []any{
		chat(generalID, "channel", "public", "general", map[string]any{"is_member": true}),
		chat(launchID, "channel", "public", "launch",
			map[string]any{"is_member": false, "membership": nil, "description": "The launch"}),
	}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user_id": adaID, "email": "ada@example.com", "first_name": "Ada", "last_name": "Lovelace"},
		map[string]any{"user_id": bobID, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
	}})
	return f
}

// last is the last request recorded.
func last(t *testing.T, f *testhelpers.SignedIn) testhelpers.Call {
	t.Helper()
	calls := f.Calls()
	require.NotEmpty(t, calls)
	return calls[len(calls)-1]
}

func TestList(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	for _, args := range [][]string{{"ch"}, {"chats", "ls"}} {
		code, stdout, stderr := f.Run(t, args...)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Contains(t, stdout, generalID+"\t#general\tchannel\tpublic\t2\t1\t3\t")
		assert.Contains(t, stdout, directID+"\tAda Lovelace\tdirect\tprivate\t0\t0\t2\t")
		assert.Contains(t, stdout, groupID+"\ta group of 3 members\tgroup\t")
	}
	for args, want := range map[string]string{
		"--unread": generalID + "\n", "--kind=topic": topicID + "\n", "--limit=1": generalID + "\n",
	} {
		code, stdout, stderr := f.Run(t, "-q", "ch", "ls", args)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Equal(t, want, stdout, args)
	}
	code, stdout, stderr := f.Run(t, "--json", "ch", "ls", "-u")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, `"unread": 2`)
	assert.Contains(t, stdout, `"last_seq": 42`)
	code, _, _ = f.Run(t, "ch", "ls", "--kind", "room")
	assert.Equal(t, exitcode.Usage, code)
}

func TestDirectory(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, stderr := f.Run(t, "ch", "dir", "--sort", "members", "--name", "la")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, launchID+"\t#launch\tno\t3\tThe launch")
	assert.Equal(t, "name=la&order=members", last(t, f).Query)
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	for _, id := range []string{generalID, directID, topicID, launchID} {
		f.Answer("GET /chats/"+id+"/members", http.StatusOK, map[string]any{"list": []any{
			map[string]any{
				"user": adaID, "role": "admin", "joined_at": "2026-12-01T10:00:00Z", "last_read_seq": 1,
				"notify": "all", "muted": false, "hidden": false,
			},
		}})
		f.Answer("GET /chats/"+id+"/pins", http.StatusOK, map[string]any{"list": []any{map[string]any{
			"pinned_at": "2026-12-01T10:00:00Z", "message": map[string]any{
				"id": messageID, "chat": id, "seq": 1, "author": bobID, "kind": "text", "body": "Read\nthis",
				"created_at": "2026-12-01T10:00:00Z",
			},
		}}})
	}
	for ref, want := range map[string]string{
		generalID: "#general", "General": "#general", "ch:general": "#general", "#general": "#general",
		"@ada@example.com": "Ada Lovelace", "ada@example.com": "Ada Lovelace", "ship the cart": "Ship the cart",
		"124": "Ship the cart", "launch": "#launch",
	} {
		code, stdout, stderr := f.Run(t, "ch", "show", ref)
		require.Equal(t, exitcode.OK, code, "%s: %s", ref, stderr)
		assert.Contains(t, stdout, want, ref)
		assert.Contains(t, stdout, "Ada Lovelace (admin)")
		assert.Contains(t, stdout, "Bob Martin: Read this")
	}
	for _, ref := range []string{"nothing", "ch:Ship the cart", "@bob@example.com"} {
		code, _, _ := f.Run(t, "ch", "show", ref)
		assert.Equal(t, exitcode.NotFound, code, ref)
	}
}

func TestCreate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /chats/", http.StatusCreated, chat(launchID, "channel", "closed", "launch", nil))
	code, _, stderr := f.Run(t, "ch", "create", "launch", "--visibility", "closed", "--description", "The launch",
		"--member", "ada@example.com", "--members-invite=false")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "channel #launch created")
	assert.Equal(t, map[string]any{
		"kind": "channel", "name": "launch", "visibility": "closed", "description": "The launch",
		"members": []any{adaID}, "members_can_invite": false,
	}, last(t, f).Body)
	code, _, stderr = f.Run(t, "ch", "create", "secret", "--visibility", "private")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "bp e2ee setup", "this machine would start its encryption")
}

func TestUpdateDelete(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PATCH /chats/"+generalID, http.StatusOK, chat(generalID, "channel", "public", "all", nil))
	f.Answer("DELETE /chats/"+generalID, http.StatusNoContent, nil)
	code, _, stderr := f.Run(t, "ch", "update", "general", "--name", "all", "--description", "", "--archived=false")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{"name": "all", "description": "", "archived": false}, last(t, f).Body)
	code, _, _ = f.Run(t, "ch", "update", "general")
	assert.Equal(t, exitcode.Usage, code)

	code, _, _ = f.Run(t, "ch", "rm", "general")
	assert.Equal(t, exitcode.Usage, code, "needs --yes")
	assert.NotEqual(t, http.MethodDelete, last(t, f).Method)
	code, _, stderr = f.Run(t, "--yes", "ch", "rm", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, http.MethodDelete, last(t, f).Method)
}

func TestJoinLeave(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /chats/"+launchID+"/join", http.StatusOK, chat(launchID, "channel", "public", "launch", nil))
	f.Answer("POST /chats/"+generalID+"/leave", http.StatusNoContent, nil)
	f.Answer("POST /chats/"+secretID+"/leave", http.StatusNoContent, nil)
	code, _, stderr := f.Run(t, "ch", "join", "launch")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "#launch joined")
	code, _, stderr = f.Run(t, "ch", "leave", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	code, _, _ = f.Run(t, "ch", "leave", "secret")
	assert.Equal(t, exitcode.Usage, code, "only an invitation lets the user back in: needs --yes")
	code, _, stderr = f.Run(t, "--yes", "ch", "leave", "secret")
	require.Equal(t, exitcode.OK, code, stderr)
	code, _, stderr = f.Run(t, "ch", "leave", "ada@example.com")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "--hide")
}

func TestMembers(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	member := map[string]any{
		"user": adaID, "role": "admin", "joined_at": "2026-12-01T10:00:00Z", "last_read_seq": 1,
		"notify": "all", "muted": false, "hidden": false,
	}
	path := "/chats/" + generalID + "/members"
	f.Answer("GET "+path, http.StatusOK, map[string]any{"list": []any{member}})
	f.Answer("POST "+path, http.StatusOK, map[string]any{"added": []any{adaID, bobID}})
	f.Answer("PATCH "+path+"/"+adaID, http.StatusOK, member)
	f.Answer("DELETE "+path+"/"+adaID, http.StatusNoContent, nil)
	code, stdout, stderr := f.Run(t, "ch", "m", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, adaID+"\tAda Lovelace\tadmin\t2026-12-01")

	code, _, stderr = f.Run(t, "ch", "m", "add", "general", "ada@example.com", "bob@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{"users": []any{adaID, bobID}}, last(t, f).Body)
	assert.NotContains(t, stderr, "encrypted")

	code, _, stderr = f.Run(t, "ch", "m", "role", "general", "ada@example.com", "--role", "admin")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{"role": "admin"}, last(t, f).Body)
	code, _, _ = f.Run(t, "ch", "m", "role", "general", "ada@example.com", "--role", "boss")
	assert.Equal(t, exitcode.Usage, code)

	code, _, stderr = f.Run(t, "ch", "m", "rm", "general", "ada@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "ada@example.com removed from #general")

	f.Answer("POST /chats/"+secretID+"/members", http.StatusOK, map[string]any{"added": []any{adaID}})
	code, _, stderr = f.Run(t, "ch", "m", "add", "secret", "ada@example.com")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "This chat is encrypted")
}

func TestBans(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	path := "/chats/" + generalID + "/bans"
	f.Answer("GET "+path, http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user": adaID, "banned_by": bobID, "created_at": "2026-12-01T10:00:00Z"},
	}})
	f.Answer("PUT "+path+"/"+adaID, http.StatusNoContent, nil)
	f.Answer("DELETE "+path+"/"+adaID, http.StatusNoContent, nil)
	code, stdout, stderr := f.Run(t, "ch", "bans", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, adaID+"\tAda Lovelace\tBob Martin\t2026-12-01")
	for verb, method := range map[string]string{"add": http.MethodPut, "rm": http.MethodDelete} {
		code, _, stderr = f.Run(t, "ch", "bans", verb, "general", "ada@example.com")
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Equal(t, method, last(t, f).Method)
	}
}

func TestPrefs(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PATCH /chats/"+generalID+"/prefs", http.StatusOK, map[string]any{
		"user": bobID, "role": "member", "joined_at": "2026-12-01T10:00:00Z", "last_read_seq": 1,
		"notify": "mentions", "muted": true, "muted_until": "2030-01-01T10:00:00Z", "hidden": false,
	})
	code, stdout, stderr := f.Run(t, "ch", "prefs", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "all")

	code, _, stderr = f.Run(t, "ch", "prefs", "general", "--mute", "in 2h", "--notify", "mentions")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "#general: notifications mentions, muted until 2030-01-01")
	body := last(t, f).Body
	assert.Equal(t, "mentions", body["notify"])
	assert.Equal(t, true, body["muted"])
	until, _ := body["muted_until"].(string)
	at, err := time.Parse(time.RFC3339, until)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(2*time.Hour), at, time.Minute)

	code, _, stderr = f.Run(t, "ch", "prefs", "general", "--mute", "off", "--hide")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{"muted": false, "hidden": true}, last(t, f).Body)
	for _, args := range [][]string{{"--mute", "soon"}, {"--mute", "2020-01-01"}, {"--notify", "some"}} {
		code, _, _ = f.Run(t, append([]string{"ch", "prefs", "general"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestNotifications(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /chats/notifications", http.StatusOK, map[string]any{"email": "batched"})
	f.Answer("PUT /chats/notifications", http.StatusOK, map[string]any{"email": "daily"})
	code, stdout, stderr := f.Run(t, "ch", "n", "get")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "batched")
	code, _, stderr = f.Run(t, "ch", "n", "set", "--email", "daily")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, map[string]any{"email": "daily"}, last(t, f).Body)
	code, _, _ = f.Run(t, "ch", "n", "set", "--email", "never")
	assert.Equal(t, exitcode.Usage, code)
}

func TestRead(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /chats/"+generalID+"/read", http.StatusOK, map[string]any{"last_read_seq": 42})
	f.Answer("POST /chats/"+generalID+"/threads/"+messageID+"/read", http.StatusOK, map[string]any{"last_read_seq": 42})
	code, _, stderr := f.Run(t, "ch", "read", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.InDelta(t, 42, last(t, f).Body["seq"], 0)
	code, _, stderr = f.Run(t, "ch", "read", "general", "--thread", messageID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, last(t, f).Path, "/threads/")

	// By the number of its first message, or of a reply.
	f.Instance.Handle("GET /chats/"+generalID+"/messages", func(w http.ResponseWriter, r *http.Request) {
		m := map[string]any{
			"id": messageID, "chat": generalID, "seq": 7, "author": adaID, "kind": "text", "body": "Hi",
			"created_at": "2026-12-20T10:00:00Z",
		}
		if r.URL.Query().Get("after") == "7" {
			m["id"], m["seq"], m["thread_root"] = directID, 8, messageID
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"list": []any{m}})
	})
	for _, number := range []string{"7", "8"} {
		code, _, stderr = f.Run(t, "ch", "read", "general", "-t", number)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Contains(t, last(t, f).Path, "/threads/"+messageID+"/read", number)
	}
	code, _, _ = f.Run(t, "ch", "read", "general", "-t", "nope")
	assert.Equal(t, exitcode.NotFound, code)
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	code, stdout, _ := f.Run(t, "chats", "show", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "general")
	assert.Contains(t, stdout, directID+":Ada Lovelace")
	code, stdout, _ = f.Run(t, "chats", "join", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "launch")
	assert.NotContains(t, stdout, "general", "already in it")
}
