package groups_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/groups"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	adaID    = "0199a000-0000-7000-8000-00000000f001"
	bobID    = "0199a000-0000-7000-8000-00000000f002"
	designID = "0199a000-0000-7000-8000-00000000f003"
	salesID  = "0199a000-0000-7000-8000-00000000f004"
)

type object = map[string]any

func TestList(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	stdout := ok(t, f, "ls")
	assert.Contains(t, stdout, designID+"\tDesign\t1\tWho draws")
	assert.Contains(t, stdout, salesID+"\tNorth sales\t0\t")
	before := len(f.Calls())
	ok(t, f, "ls", "north", "sales")
	assert.Equal(t, "text=north%20sales", f.Calls()[before].Query)
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	stdout := ok(t, f, "show", "design")
	for _, want := range []string{designID, "Design", "Who draws", "Ada Lovelace (ada@example.com)", "2026-12-01"} {
		assert.Contains(t, stdout, want)
	}
	var out struct {
		Name    string   `json:"name"`
		Members []object `json:"members"`
	}
	require.NoError(t, json.Unmarshal([]byte(ok(t, f, "show", designID, "--json")), &out))
	assert.Equal(t, "Design", out.Name)
	require.Len(t, out.Members, 1)
	assert.Equal(t, adaID, out.Members[0]["user_id"])
	fails(t, f, exitcode.Usage, "show")
	fails(t, f, exitcode.NotFound, "show", "nobody")
}

func TestCreate(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	f.Answer("POST /workspaces/groups", 201, group(designID, "Ops", "", 2))
	assert.Contains(
		t,
		says(t, f, "create", "Ops", "--description", "Who runs it", "-m", "ada@example.com", "-m", bobID),
		"group Ops created, with 2 members",
	)
	says(t, f, "add", "Empty")
	got := sent(f, http.MethodPost)
	require.Len(t, got, 2)
	assert.JSONEq(t, `{"name":"Ops","description":"Who runs it","members":["`+adaID+`","`+bobID+`"]}`, got[0])
	assert.JSONEq(t, `{"name":"Empty","description":null}`, got[1])

	fails(t, f, exitcode.Usage, "create")
	fails(t, f, exitcode.Usage, "create", "North", "sales")
	fails(t, f, exitcode.NotFound, "create", "Ops", "-m", "nobody@example.com")
	assert.Len(t, sent(f, http.MethodPost), 2, "nothing else created")
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	f.Answer("PATCH /workspaces/groups/{id}", 200, group(designID, "Drawing", "", 1))
	assert.Contains(t, says(t, f, "update", "Design", "--name", "Drawing", "--description", ""), "Drawing changed")
	says(t, f, "edit", "Design", "--name", "Drawing")
	got := sent(f, http.MethodPatch)
	require.Len(t, got, 2)
	assert.JSONEq(t, `{"name":"Drawing","description":""}`, got[0])
	assert.JSONEq(t, `{"name":"Drawing"}`, got[1], "only what is given")
	fails(t, f, exitcode.Usage, "update", "Design")
	fails(t, f, exitcode.Usage, "update", "Design", "--name", " ")
}

func TestRemove(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	f.Answer("DELETE /workspaces/groups/{id}", 204, nil)
	fails(t, f, exitcode.Usage, "rm", "Design")
	fails(t, f, exitcode.NotFound, "rm", "Design", "nobody", "--yes")
	assert.Empty(t, changes(f), "nothing done before every group is found and the question answered")
	assert.Contains(t, says(t, f, "rm", "Design", "North sales", "--yes"), "group North sales deleted")
	assert.Equal(t, []string{
		"DELETE /workspaces/groups/" + designID, "DELETE /workspaces/groups/" + salesID,
	}, changes(f))
}

func TestMembers(t *testing.T) {
	t.Parallel()
	f := workspace(t)
	f.Answer("POST /workspaces/groups/{id}/members", 200, group(designID, "Design", "", 2))
	f.Answer("DELETE /workspaces/groups/{id}/members/{user}", 204, nil)
	assert.Contains(t, ok(t, f, "members", "ls", "Design"), "ada@example.com\tAda Lovelace\tDesigner\t2026-12-02")
	assert.Contains(t, says(t, f, "members", "add", "Design", "bob@example.com"), "bob@example.com added to Design")
	assert.JSONEq(t, `{"users":["`+bobID+`"]}`, sent(f, http.MethodPost)[0])
	assert.Contains(t, says(t, f, "members", "rm", "Design", "ada@example.com"), "ada@example.com removed from Design")
	assert.Equal(t, "DELETE /workspaces/groups/"+designID+"/members/"+adaID, changes(f)[1])
	fails(t, f, exitcode.Usage, "members", "add", "Design")
	fails(t, f, exitcode.Usage, "members", "ls")
}

func group(id, name, description string, members int) object {
	g := object{
		"id": id, "name": name, "members_count": members,
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}
	if description != "" {
		g["description"] = description
	}
	return g
}

func person(id, email, first, last string) object {
	return object{
		"user_id": id, "email": email, "first_name": first, "last_name": last, "account": "active", "kind": "person",
		"since": "2026-12-01T10:00:00Z", "added_on": "2026-12-02T10:00:00Z", "is_admin": false,
		"position": "Designer", "picture": nil, "bot": nil,
	}
}

// workspace has two groups, Design with ada, and North sales, empty.
func workspace(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, groups.Command)
	ada, bob := person(adaID, "ada@example.com", "Ada", "Lovelace"), person(bobID, "bob@example.com", "Bob", "Martin")
	f.Answer("GET api.example.com/workspaces/members", 200, object{"list": []object{ada, bob}})
	f.Answer("GET /workspaces/groups", 200, object{"list": []object{
		group(designID, "Design", "Who draws", 1), group(salesID, "North sales", "", 0),
	}})
	f.Answer("GET /workspaces/groups/{id}/members", 200, object{"list": []object{ada}})
	return f
}

// ok runs bp groups, which must work, and returns its stdout.
func ok(t *testing.T, f *testhelpers.SignedIn, args ...string) string {
	t.Helper()
	code, stdout, stderr := f.Run(t, append([]string{"g"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stdout
}

// says runs bp groups, which must work, and returns its messages.
func says(t *testing.T, f *testhelpers.SignedIn, args ...string) string {
	t.Helper()
	code, _, stderr := f.Run(t, append([]string{"g"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stderr
}

// fails runs bp groups, which must fail with code.
func fails(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) {
	t.Helper()
	got, _, stderr := f.Run(t, append([]string{"g"}, args...)...)
	require.Equal(t, code, got, stderr)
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
