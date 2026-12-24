package members_test

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/members"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	adaID   = "0199a000-0000-7000-8000-00000000e001"
	bobID   = "0199a000-0000-7000-8000-00000000e002"
	zoeID   = "0199a000-0000-7000-8000-00000000e003"
	groupID = "0199a000-0000-7000-8000-00000000e004"
	fileID  = "0199a000-0000-7000-8000-00000000e005"
)

type object = map[string]any

func TestList(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	stdout := ok(t, f, "ls")
	assert.Contains(t, stdout, "ada@example.com\tAda Lovelace\tadmin\tDesigner\tactive\t2026-12-01")
	assert.Contains(t, stdout, "bob@example.com\tBob Martin\tmember\t\tinvited")

	first := func(args ...string) []string {
		var emails []string
		for line := range strings.Lines(ok(t, f, append([]string{"ls", "-q"}, args...)...)) {
			emails = append(emails, strings.TrimSpace(line))
		}
		return emails
	}
	assert.Equal(t, []string{"bob@example.com", "zoe@example.com"}, first("--role", "member"))
	assert.Equal(t, []string{"bob@example.com"}, first("--role", "member", "--limit", "1"))
	assert.Equal(t, []string{"bob@example.com"}, first("--status", "invited"))
	assert.Equal(t, []string{"zoe@example.com"}, first("--status", "disabled"))
	assert.Equal(t, []string{"ada@example.com", "zoe@example.com"}, first("--group", "Design"))
	assert.Empty(t, first("--group", "Design", "--status", "invited"))

	before := len(f.Calls())
	ok(t, f, "ls", "ada", "love", "--role", "admin", "--sort", "joined")
	ok(t, f, "ls", "--bots")
	calls := f.Calls()[before:]
	require.Len(t, calls, 2)
	query, err := url.ParseQuery(calls[0].Query)
	require.NoError(t, err)
	assert.Equal(t, "admin=true&kind=person&order=joined&text=ada+love", query.Encode())
	assert.Equal(t, "kind=bot", calls[1].Query)

	for _, args := range [][]string{{"--role", "boss"}, {"--status", "gone"}, {"--sort", "email"}} {
		fails(t, f, exitcode.Usage, append([]string{"ls"}, args...)...)
	}
	fails(t, f, exitcode.NotFound, "ls", "--group", "None")
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	stdout := ok(t, f, "show", "ada@example.com")
	for _, want := range []string{"Ada Lovelace", "Designer", "admin", "Europe/Paris", adaID, fileID} {
		assert.Contains(t, stdout, want)
	}
	assert.Contains(t, ok(t, f, "show", bobID), "invited")
	fails(t, f, exitcode.Usage, "show")
	fails(t, f, exitcode.NotFound, "show", "nobody@example.com")
}

func TestInvite(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	f.Answer("POST /workspaces/members", 201, member(bobID, "bob@example.com", "Bob", "Martin", object{
		"account":         "pending",
		"activation_link": "https://team.example.com/activate#1",
		"groups":          []any{},
		"projects":        []any{},
	}))
	stderr := says(t, f, "invite", "Ada Lovelace <ada@example.com>", "Bob van der Berg <bob@example.com>",
		"--role", "admin", "--group", "Design", "--position", "Designer, lead", "--locale", "fr_FR")
	assert.Contains(t, stderr, "https://team.example.com/activate#1")
	assert.Contains(t, stderr, "bob@example.com invited")
	got := sent(f, http.MethodPost)
	require.Len(t, got, 2)
	assert.JSONEq(t, `{"email":"bob@example.com","first_name":"Bob","last_name":"van der Berg","admin":true,
		"position":"Designer, lead","locale":"fr_FR","groups":["`+groupID+`"],
		"middle_name":null,"nickname":null,"title":null}`, got[1])

	ok(t, f, "add", "zoe@example.com", "--first-name", "Zoe", "--last-name", "Zed")
	assert.Contains(t, sent(f, http.MethodPost)[2], `"last_name":"Zed"`)

	for _, args := range [][]string{
		{}, {"zoe"}, {"zoe@example.com"}, {"Zoe <zoe@example.com>"}, {"Zoe Z <z@example.com>", "--role", "boss"},
		{"Zoe Z <z@example.com>", "--locale", "xx"},
		{"a@example.com", "b@example.com", "--first-name", "A", "--last-name", "B"},
	} {
		fails(t, f, exitcode.Usage, append([]string{"invite"}, args...)...)
	}
	assert.Len(t, sent(f, http.MethodPost), 3, "nobody else invited")
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	f.Answer("PATCH /workspaces/members/{id}", 200, member(adaID, "ada@example.com", "Ada", "Byron", nil))
	assert.Contains(
		t,
		says(t, f, "update", "ada@example.com", "--last-name", "Byron", "--position", ""),
		"ada@example.com changed",
	)
	require.Len(t, sent(f, http.MethodPatch), 1)
	assert.JSONEq(t, `{"last_name":"Byron","position":""}`, sent(f, http.MethodPatch)[0], "only what is given")
	fails(t, f, exitcode.Usage, "update", "ada@example.com")
}

func TestChanges(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	f.Answer("PUT /workspaces/admins/{id}", 204, nil)
	f.Answer("DELETE /workspaces/admins/{id}", 204, nil)
	f.Answer("DELETE /workspaces/members/{id}/sessions", 200, object{"ended": 2})
	f.Answer("DELETE /workspaces/members/{id}/picture", 204, nil)
	f.Answer("DELETE /workspaces/members/{id}", 204, nil)
	f.Answer("POST /workspaces/members/{id}/invitation", 200, object{})

	for _, args := range [][]string{
		{"rm", "bob@example.com"}, {"sign-out", "bob@example.com"}, {"picture", "rm", "bob@example.com"},
	} {
		fails(t, f, exitcode.Usage, args...)
	}
	fails(t, f, exitcode.Usage, "admin", "grant")
	fails(t, f, exitcode.NotFound, "admin", "grant", "bob@example.com", "nobody@example.com")
	assert.Empty(t, changes(f), "nothing done before every member is found and the question answered")

	assert.Contains(t, says(t, f, "admin", "grant", "bob@example.com", "zoe@example.com"),
		"zoe@example.com is an admin of the workspace")
	says(t, f, "admin", "revoke", "ada@example.com")
	assert.Contains(t, says(t, f, "sign-out", "bob@example.com", "--yes"), "2 sessions ended")
	says(t, f, "picture", "rm", "ada@example.com", "--yes")
	assert.Contains(t, says(t, f, "resend", "bob@example.com"), "invitation sent again to bob@example.com")
	says(t, f, "rm", "bob@example.com", "--yes")
	assert.Equal(t, []string{
		"PUT /workspaces/admins/" + bobID, "PUT /workspaces/admins/" + zoeID, "DELETE /workspaces/admins/" + adaID,
		"DELETE /workspaces/members/" + bobID + "/sessions", "DELETE /workspaces/members/" + adaID + "/picture",
		"POST /workspaces/members/" + bobID + "/invitation", "DELETE /workspaces/members/" + bobID,
	}, changes(f))

	var out []struct {
		Member object `json:"member"`
		Ended  int    `json:"ended"`
	}
	require.NoError(t, json.Unmarshal([]byte(ok(t, f, "sign-out", "bob@example.com", "--yes", "--json")), &out))
	require.Len(t, out, 1)
	assert.Equal(t, 2, out[0].Ended)
}

// What was done before a failure is said.
func TestChangeFails(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	f.Instance.Handle("PUT /workspaces/admins/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == zoeID {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":"Forbidden","message":"not you"}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	stderr := fails(t, f, exitcode.Forbidden, "admin", "grant", "bob@example.com", "zoe@example.com")
	assert.Contains(t, stderr, "bob@example.com is an admin")
	assert.NotContains(t, stderr, "zoe@example.com is an admin")
}

func TestPictureSet(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	const png = "\x89PNG\r\n\x1a\n"
	var got, kind string
	f.Instance.Handle("PUT /workspaces/members/{id}/picture", func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		got, kind = string(data), r.Header.Get("Content-Type")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(member(bobID, "bob@example.com", "Bob", "Martin", nil))
	})
	f.Sys.Stdin = png
	assert.Contains(t, says(t, f, "picture", "set", "bob@example.com", "-"), "picture of bob@example.com set")
	assert.Equal(t, png, got)
	assert.Equal(t, "image/png", kind)
	fails(t, f, exitcode.Usage, "picture", "set", "bob@example.com")
}

func member(id, email, first, last string, more object) object {
	m := object{
		"user_id": id, "email": email, "first_name": first, "last_name": last, "account": "active", "kind": "person",
		"since": "2026-12-01T10:00:00Z", "is_admin": false, "position": nil, "picture": nil, "bot": nil,
	}
	maps.Copy(m, more)
	return m
}

// workspace is one of three members: ada, its admin, bob, invited, and
// zoe, whose account is disabled.
func workspace(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, members.Command)
	people := []object{
		member(adaID, "ada@example.com", "Ada", "Lovelace", object{
			"is_admin": true, "position": "Designer", "time_zone": "Europe/Paris",
			"picture": object{"id": fileID, "color": "#ff0000"},
		}),
		member(bobID, "bob@example.com", "Bob", "Martin", object{"account": "pending"}),
		member(zoeID, "zoe@example.com", "Zoe", "Zed", object{"account": "disabled"}),
	}
	// The seeded instance has members of its own: a pattern with the host
	// comes first.
	f.Answer("GET api.example.com/workspaces/members", 200, object{"list": people})
	for _, p := range people {
		id, _ := p["user_id"].(string)
		f.Answer("GET /workspaces/members/"+id, 200, p)
	}
	f.Answer("GET /workspaces/groups", 200, object{"list": []any{
		object{"id": groupID, "name": "Design", "members_count": 2, "created_at": "2026-12-01T10:00:00Z"},
	}})
	f.Answer("GET /workspaces/groups/{id}/members", 200, object{"list": []any{people[0], people[2]}})
	return f
}

// ok runs bp members, which must work, and returns its stdout.
func ok(t *testing.T, f *testhelpers.SignedIn, args ...string) string {
	t.Helper()
	code, stdout, stderr := f.Run(t, append([]string{"mb"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stdout
}

// says runs bp members, which must work, and returns its messages.
func says(t *testing.T, f *testhelpers.SignedIn, args ...string) string {
	t.Helper()
	code, _, stderr := f.Run(t, append([]string{"mb"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stderr
}

// fails runs bp members, which must fail with code, and returns its
// messages.
func fails(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) string {
	t.Helper()
	got, _, stderr := f.Run(t, append([]string{"mb"}, args...)...)
	require.Equal(t, code, got, stderr)
	return stderr
}

// sent are the bodies of the requests of method.
func sent(f *testhelpers.SignedIn, method string) []string {
	var list []string
	for i, c := range f.Calls() {
		if c.Method == method {
			list = append(list, f.Bodies()[i])
		}
	}
	return list
}

// changes are the requests that change something.
func changes(f *testhelpers.SignedIn) []string {
	var list []string
	for _, c := range f.Calls() {
		if c.Method != http.MethodGet {
			list = append(list, strings.Join([]string{c.Method, c.Path}, " "))
		}
	}
	return list
}
