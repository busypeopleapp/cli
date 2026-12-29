package calls_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/calls"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	generalID = "0199e000-0000-7000-8000-000000000001"
	quietID   = "0199e000-0000-7000-8000-000000000002"
	nowID     = "0199e000-0000-7000-8000-000000000011"
	pastID    = "0199e000-0000-7000-8000-000000000012"
	zoeID     = "0199e000-0000-7000-8000-000000000021"
	yanID     = "0199e000-0000-7000-8000-000000000022"
	beachID   = "0199e000-0000-7000-8000-000000000031"
	officeID  = "0199e000-0000-7000-8000-000000000032"
	newID     = "0199e000-0000-7000-8000-000000000033"
	acmeID    = "0199e000-0000-7000-8000-000000000041"
	acmeUser  = "0199e000-0000-7000-8000-000000000042"
	otherUser = "0199e000-0000-7000-8000-000000000043"
	storeID   = "0199e000-0000-7000-8000-000000000051"
	// storeProject is the project store of testhelpers.
	storeProject = "0199b000-0000-7000-8000-000000000101"
	route        = "/chats/" + generalID + "/calls"
)

func device(user, name string, left any) any {
	p := map[string]any{
		"user": user, "device": "D", "external": name != "", "joined_at": "2026-12-20T10:00:00Z", "left_at": left,
	}
	if name != "" {
		p["name"] = name
	}
	return p
}

func call(id string, ended any, participants ...any) map[string]any {
	c := map[string]any{
		"id": id, "chat": generalID, "kind": "video", "ring": false, "started_at": "2026-12-20T10:00:00Z",
		"started_by": testhelpers.BobID, "ended_at": ended, "participants": participants,
	}
	if ended != nil {
		c["end_reason"] = "empty"
	}
	return c
}

func guest(id, email, name, state string) any {
	return map[string]any{
		"id": id, "email": email, "name": name, "state": state, "can_approve": false,
		"created_at": "2026-12-20T10:01:00Z",
	}
}

func background(id, name string, shared bool) map[string]any {
	return map[string]any{
		"id": id, "name": name, "mime_type": "image/png", "size": 2048, "width": 1920, "height": 1080,
		"owner": testhelpers.UserID, "shared": shared, "created_at": "2026-12-01T10:00:00Z",
	}
}

// signedIn is bp on a workspace where a call is going on in general, and
// none in quiet.
func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, calls.Command)
	f.Env["TZ"] = "UTC"
	chat := func(id, name string) map[string]any {
		return map[string]any{
			"id": id, "kind": "channel", "visibility": "public", "state": "open", "name": name,
			"members_can_invite": true, "is_default": false, "last_seq": 7, "messages_count": 4, "members_count": 2,
			"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z", "membership": nil,
		}
	}
	f.Answer("GET /chats/", http.StatusOK, map[string]any{
		"list": []any{chat(generalID, "general"), chat(quietID, "quiet")},
	})
	// Bob has two devices, Ada left, Zoe is a guest.
	now := call(nowID, nil,
		device(testhelpers.BobID, "", nil), device(testhelpers.BobID, "", nil),
		device(testhelpers.UserID, "", "2026-12-20T10:05:00Z"), device(zoeID, "Zoe", nil))
	f.Answer("GET "+route+"/current", http.StatusOK, now)
	f.Answer("GET /chats/"+quietID+"/calls/current", http.StatusNoContent, nil)
	f.Answer("GET "+route, http.StatusOK, map[string]any{"list": []any{
		now, call(pastID, "2026-12-20T10:12:30Z", device(testhelpers.UserID, "", "2026-12-20T10:12:30Z")),
	}})
	f.Answer("GET "+route+"/"+nowID+"/guests", http.StatusOK, map[string]any{"list": []any{
		guest(zoeID, "zoe@example.org", "Zoe", "accepted"), guest(yanID, "yan@example.org", "", "revoked"),
	}})
	f.Answer("GET "+route+"/"+pastID+"/guests", http.StatusOK, map[string]any{"list": []any{}})
	f.Answer("GET /chats/backgrounds", http.StatusOK, map[string]any{"list": []any{
		background(beachID, "beach.png", false), background(officeID, "office.png", true),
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

// changes are the requests that change something.
func changes(f *testhelpers.SignedIn) []testhelpers.Call {
	var list []testhelpers.Call
	for _, c := range f.Calls() {
		if c.Method != http.MethodGet {
			list = append(list, c)
		}
	}
	return list
}

func TestListAndCurrent(t *testing.T) {
	t.Parallel()
	f := signedIn(t)

	code, stdout, stderr := f.Run(t, "calls", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "going on")
	assert.Contains(t, stdout, "12m30s")
	assert.Contains(t, stdout, "Bob Martin, Ada Lovelace, Zoe", "once each")

	code, stdout, stderr = f.Run(t, "calls", "current", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, nowID)
	assert.Contains(t, stdout, "Bob Martin, Zoe")
	assert.NotContains(t, stdout, "Ada", "she left")

	code, stdout, stderr = f.Run(t, "--json", "calls", "current", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &got), stdout)
	assert.Equal(t, "Bob Martin", got["started_by_name"])

	code, stdout, stderr = f.Run(t, "calls", "current", "quiet")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "no call is going on in")
}

func TestEnd(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST "+route+"/"+nowID+"/end", http.StatusOK, call(nowID, "2026-12-20T10:12:30Z"))

	code, _, stderr := f.Run(t, "calls", "end", "general")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "--yes")
	assert.Empty(t, changes(f))

	code, _, stderr = f.Run(t, "--yes", "calls", "end", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "is over")
	assert.Len(t, changes(f), 1)
}

func TestGuests(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST "+route+"/"+nowID+"/guests", http.StatusCreated, map[string]any{"list": []any{
		guest(yanID, "yan@example.org", "", "pending"),
	}})
	f.Answer("DELETE "+route+"/"+nowID+"/guests/"+zoeID, http.StatusNoContent, nil)

	code, stdout, stderr := f.Run(t, "calls", "guests", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "zoe@example.org")
	assert.Contains(t, stdout, "revoked")
	code, stdout, stderr = f.Run(t, "calls", "guests", "ls", "general", "--call", pastID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.NotContains(t, stdout, "zoe@example.org")
	code, _, _ = f.Run(t, "calls", "guests", "ls", "general", "--call", "last")
	assert.Equal(t, exitcode.NotFound, code)

	code, _, stderr = f.Run(t, "calls", "guests", "invite", "general", "yan@example.org")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "yan@example.org invited to the call of")
	assert.Equal(t, []any{"yan@example.org"}, changes(f)[0].Body["emails"])
	code, _, _ = f.Run(t, "calls", "guests", "invite", "general")
	assert.Equal(t, exitcode.Usage, code)

	// Nobody is revoked when one of them is not found.
	code, _, stderr = f.Run(t, "calls", "guests", "rm", "general", "zoe@example.org", "who@example.org")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "who@example.org is no guest")
	assert.Len(t, changes(f), 1)
	code, _, stderr = f.Run(t, "calls", "guests", "revoke", "general", "zoe@example.org")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Len(t, changes(f), 2)
}

// bot is a bot of the call going on in general.
func bot(state string) map[string]any {
	return map[string]any{
		"id":          acmeID,
		"user":        acmeUser,
		"integration": storeID,
		"name":        "Acme Notes",
		"state":       state,
		"invited_at":  "2026-12-20T10:02:00Z",
		"invited_by":  map[string]any{"user": testhelpers.BobID, "name": "Bob Martin"},
	}
}

// answerBots answers that a call with the bots of the function is going on in
// general.
func answerBots(f *testhelpers.SignedIn, bots func() []any) {
	f.Answer("GET api.example.com"+route+"/current", http.StatusOK, func(*http.Request) any {
		c := call(nowID, nil, device(testhelpers.BobID, "", nil))
		c["bots"] = bots()
		return c
	})
}

func TestBots(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	bots := []any{bot("listening")}
	answerBots(f, func() []any { return bots })
	f.Answer("DELETE "+route+"/"+nowID+"/bots/"+acmeID, http.StatusNoContent, nil)

	code, stdout, stderr := f.Run(t, "calls", "current", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Bots: Acme Notes (listening)")
	code, stdout, stderr = f.Run(t, "calls", "bots", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, acmeID+"\tAcme Notes\tlistening")
	assert.Contains(t, stdout, "Bob Martin")
	code, stdout, stderr = f.Run(t, "--json", "calls", "bots", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	var list []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &list), stdout)
	assert.Equal(t, "listening", list[0]["state"])
	code, _, _ = f.Run(t, "calls", "bots", "ls", "quiet")
	assert.Equal(t, exitcode.NotFound, code)

	code, _, stderr = f.Run(t, "calls", "bots", "rm", "general", "someone")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no bot someone in the call of")
	assert.Empty(t, changes(f))
	for _, args := range [][]string{{"acme notes"}, {acmeID}, {acmeUser}, nil} {
		code, _, stderr = f.Run(t, append([]string{"calls", "bots", "rm", "general"}, args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Contains(t, stderr, "Acme Notes removed from the call of")
	}
	assert.Len(t, changes(f), 4)

	bots = []any{}
	code, stdout, stderr = f.Run(t, "calls", "current", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.NotContains(t, stdout, "Bots")
	code, _, stderr = f.Run(t, "calls", "bots", "rm", "general")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no bot is in the call of")
}

func TestInviteBot(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	member := func(id, name, handle string, able bool) any {
		return map[string]any{
			"user_id": id, "email": "", "first_name": name, "kind": "bot",
			"bot": map[string]any{"integration": storeID, "handle": handle, "can_join_calls": able},
		}
	}
	f.Answer("GET api.example.com/workspaces/members", http.StatusOK, map[string]any{"list": []any{
		member(acmeUser, "Acme Notes", "acme", true), member(otherUser, "Deaf", "deaf", false),
	}})
	f.Answer(
		"GET api.example.com/projects/store",
		http.StatusOK,
		map[string]any{"id": storeID, "slug": "store", "name": "Store"},
	)
	f.Answer("POST "+route+"/"+nowID+"/bots", http.StatusCreated, map[string]any{
		"bot": bot("invited"), "call": call(nowID, nil),
	})

	for _, ref := range []string{"@acme", "ACME", "acme notes", acmeUser} {
		code, _, stderr := f.Run(t, "calls", "bots", "invite", "general", ref)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Contains(t, stderr, "Acme Notes invited to the call of")
	}
	sent := changes(f)
	require.Len(t, sent, 4)
	assert.Equal(t, map[string]any{"bot": acmeUser}, sent[0].Body)
	code, _, stderr := f.Run(t, "calls", "bots", "invite", "general", "acme", "--project", "store")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, storeProject, changes(f)[4].Body["project"])

	code, _, stderr = f.Run(t, "calls", "bots", "invite", "general", "deaf")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "no bot deaf can join calls")
	code, _, _ = f.Run(t, "calls", "bots", "invite", "general")
	assert.Equal(t, exitcode.Usage, code)
	assert.Len(t, changes(f), 5)

	_, stdout, _ := f.Run(t, "calls", "bots", "invite", "general", "--generate-shell-completion")
	assert.Contains(t, stdout, "acme:Acme Notes")
	assert.NotContains(t, stdout, "deaf")

	f.Answer("POST api.example.com"+route+"/"+nowID+"/bots", http.StatusForbidden, map[string]any{
		"type": "NotAllowedToManageBot", "message": "only who started the call manages its bots",
	})
	code, _, stderr = f.Run(t, "calls", "bots", "invite", "general", "acme")
	assert.Equal(t, exitcode.Forbidden, code)
	assert.Contains(t, stderr, "only who started the call")
}

func TestBackgrounds(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PATCH /chats/backgrounds/"+beachID, http.StatusOK, background(beachID, "beach.png", true))
	f.Answer("PATCH /chats/backgrounds/"+officeID, http.StatusOK, background(officeID, "office.png", false))
	f.Answer("DELETE /chats/backgrounds/"+beachID, http.StatusNoContent, nil)

	code, stdout, stderr := f.Run(t, "calls", "bg", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "beach.png")
	assert.Contains(t, stdout, "1920×1080")
	assert.Contains(t, stdout, "Ada Lovelace")

	code, _, stderr = f.Run(t, "calls", "bg", "share", "beach.png")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "beach.png shared with the workspace")
	code, _, stderr = f.Run(t, "calls", "bg", "unshare", officeID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "office.png no longer shared")
	sent := changes(f)
	require.Len(t, sent, 2)
	assert.Equal(t, map[string]any{"shared": true}, sent[0].Body)
	assert.Equal(t, map[string]any{"shared": false}, sent[1].Body)

	code, _, _ = f.Run(t, "calls", "bg", "rm", "beach.png")
	assert.Equal(t, exitcode.Usage, code, "asks first")
	code, _, _ = f.Run(t, "--yes", "calls", "bg", "rm", "beach.png", "moon.png")
	assert.Equal(t, exitcode.NotFound, code)
	assert.Len(t, changes(f), 2)
	code, _, stderr = f.Run(t, "--yes", "calls", "bg", "rm", "beach.png")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "beach.png deleted")
}

func TestAddBackground(t *testing.T) {
	t.Parallel()
	var picture bytes.Buffer
	require.NoError(t, png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 2, 2))))
	dir := t.TempDir()
	path, notes := filepath.Join(dir, "sea.png"), filepath.Join(dir, "notes.txt")
	require.NoError(t, os.WriteFile(path, picture.Bytes(), 0o600))
	require.NoError(t, os.WriteFile(notes, []byte("Hello"), 0o600))
	file := map[string]any{
		"id": newID, "name": "sea.png", "mime_type": "image/png", "size": picture.Len(), "status": "ready",
		"created_at": "2026-12-01T10:00:00Z", "variants": []any{},
	}
	signed := func(status int, out any) *testhelpers.SignedIn {
		f := signedIn(t)
		f.Answer("POST /files", http.StatusCreated, file)
		f.Instance.Handle("PUT /files/"+newID+"/content", func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(file)
		})
		f.Answer("DELETE /files/"+newID, http.StatusNoContent, nil)
		f.Answer("POST /chats/backgrounds", status, out)
		return f
	}

	f := signed(http.StatusCreated, background(newID, "sea.png", true))
	code, _, stderr := f.Run(t, "calls", "bg", "add", path, "--shared")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, "sea.png added to your backgrounds")
	sent := changes(f)
	require.Len(t, sent, 2)
	assert.Equal(t, true, sent[0].Body["background"])
	assert.Equal(t, map[string]any{"file": newID, "shared": true}, sent[1].Body)

	code, _, stderr = f.Run(t, "calls", "bg", "add", path, notes)
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "notes.txt is not a JPEG, PNG or WebP image")
	assert.Len(t, changes(f), 2, "nothing is sent")

	// One too many: its file doesn't stay.
	f = signed(http.StatusConflict, map[string]any{"type": "Conflict", "message": "5 backgrounds at most"})
	code, _, stderr = f.Run(t, "calls", "bg", "add", path)
	assert.NotEqual(t, exitcode.OK, code)
	assert.Contains(t, stderr, "5 backgrounds at most")
	sent = changes(f)
	assert.Equal(t, http.MethodDelete, sent[len(sent)-1].Method)
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	complete := func(args ...string) string {
		_, stdout, _ := f.Run(t, append(args, "--generate-shell-completion")...)
		return stdout
	}
	guests := complete("calls", "guests", "revoke", "general")
	assert.Contains(t, guests, "zoe@example.org")
	assert.NotContains(t, guests, "yan@example.org", "no longer invited")
	assert.Contains(t, complete("calls", "guests", "ls", "general", "--call"), pastID)
	assert.Contains(t, complete("calls", "bg", "share"), "beach.png")
	assert.Contains(t, complete("calls", "current"), "general")
}
