package admin_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestUsersList(t *testing.T) {
	t.Parallel()
	f := instance(t)
	stdout, _ := runs(t, f, "ls", "example.com")
	assert.Contains(t, stdout, "ada@example.com\tinstance admin\tactive\t2026-12-01")
	assert.Contains(t, stdout, "bob@example.com\t\tno password\t2026-12-01")
	assert.Contains(t, stdout, "nina@example.com\t\tinvited\t")
	runs(t, f, "ls", "--sort", "account")
	stdout, _ = runs(t, f, "ls", "--bots", "--sort", "role")
	assert.Contains(t, stdout, "deploy@example.com\t\tbot\t")
	var queries []string
	for _, c := range f.Calls() {
		if c.Path == "/users" {
			queries = append(queries, c.Query)
		}
	}
	assert.Equal(
		t,
		[]string{"email=example.com&order=email", "order=active&order_desc=true", "order=role&bots=true"},
		queries,
	)
	refused(t, f, exitcode.Usage, "ls", "--sort", "size")
}

func TestUsersShow(t *testing.T) {
	t.Parallel()
	f := instance(t)
	for _, ref := range []string{"ada@example.com", adaID} {
		stdout, _ := runs(t, f, "show", ref)
		for _, want := range []string{adaID, "Ada Lovelace", "instance admin", "active", "In Design", "of the device"} {
			assert.Contains(t, stdout, want, ref)
		}
	}
	stdout, _ := runs(t, f, "show", "nina@example.com")
	assert.Regexp(t, `In Design\W+Dr Nina Martin \(nin\)`, stdout)
	assert.Contains(t, stdout, "Europe/Paris")
	refused(t, f, exitcode.NotFound, "show", "ad@example.com")
	refused(t, f, exitcode.Usage, "show")
	refused(t, f, exitcode.Usage, "show", "ada@example.com", "bob@example.com")
}

func TestUsersUpdate(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("PATCH /users/{id}", 200, user(bobID, "bob@example.com", false))
	_, said := runs(t, f, "update", "bob@example.com", "--locale", "fr_FR", "--timezone", "")
	assert.Contains(t, said, "bob@example.com changed")
	runs(t, f, "edit", "bob@example.com", "--timezone", "Asia/Tokyo", "--disabled=false", "--instance-admin=false")
	refused(t, f, exitcode.Usage, "update", "bob@example.com", "--disabled")
	refused(t, f, exitcode.Usage, "update", "bob@example.com", "--instance-admin")
	refused(t, f, exitcode.Usage, "update", "ada@example.com", "--instance-admin=false")
	runs(t, f, "update", "bob@example.com", "--disabled", "--yes")
	runs(t, f, "update", "ada@example.com", "--instance-admin=false", "--yes")
	got := sent(f, http.MethodPatch)
	require.Len(t, got, 4, "what takes or gives rights asks first")
	assert.JSONEq(t, `{"locale":"fr_FR","time_zone":null}`, got[0])
	assert.JSONEq(t, `{"active":true,"instance_admin":false,"time_zone":"Asia/Tokyo"}`, got[1])
	assert.JSONEq(t, `{"active":false}`, got[2])
	assert.JSONEq(t, `{"instance_admin":false}`, got[3])

	refused(t, f, exitcode.Usage, "update", "bob@example.com")
	refused(t, f, exitcode.Usage, "update", "bob@example.com", "--locale", "xx_XX")
	refused(t, f, exitcode.Forbidden, "update", "me", "--disabled", "--yes")
	refused(t, f, exitcode.Forbidden, "update", "me", "--instance-admin=false", "--yes")
	refused(t, f, exitcode.Forbidden, "update", botID, "--disabled", "--yes")
	assert.Len(t, sent(f, http.MethodPatch), 4, "nobody locks themselves out, and a bot is its integration's")
	runs(t, f, "update", "me", "--locale", "en_US")
}

func TestUsersNames(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("PATCH /users/"+adaID+"/names/{workspace...}", 200,
		object{"first_name": "Ada", "last_name": "King", "nickname": "ada"})
	f.Answer("PATCH /users/"+adaID+"/names", 200,
		object{"first_name": "Ada", "last_name": "King", "nickname": "ada"})
	f.Answer("PATCH /users/"+bobID+"/names", 200, object{})
	f.Answer("PATCH /users/"+ninaID+"/names/{workspace...}", 200, object{"first_name": "Nina", "last_name": "King"})
	_, said := runs(t, f, "names", "ada@example.com", "design", "--last-name", "King", "--nickname", "ada")
	assert.Contains(t, said, "ada@example.com is Ada King (ada) in Design")
	_, said = runs(t, f, "names", "ada@example.com", "--last-name", "King", "--title", "")
	assert.Contains(t, said, "ada@example.com is Ada King (ada) in the instance")
	_, said = runs(t, f, "names", "bob@example.com", "--first-name", "")
	assert.Contains(t, said, "bob@example.com has no name in the instance anymore")
	assert.Equal(t, []string{
		"PATCH /users/" + adaID + "/names/" + designID, "PATCH /users/" + adaID + "/names",
		"PATCH /users/" + bobID + "/names",
	}, changes(f))
	got := sent(f, http.MethodPatch)
	var in object
	require.NoError(t, json.Unmarshal([]byte(got[0]), &in))
	assert.Equal(t, "King", in["last_name"])
	assert.Equal(t, "Ada", in["first_name"], "the name of the instance showed there until now")
	in = object{}
	require.NoError(t, json.Unmarshal([]byte(got[1]), &in))
	assert.Nil(t, in["first_name"], "null changes nothing")
	assert.Empty(t, in["title"])
	assert.NotNil(t, in["title"], "empty, it is cleared")

	stdout, _ := runs(t, f, "names", "ada@example.com", "Design", "--nickname", "ada", "--json")
	assert.Contains(t, stdout, `"workspace": "design"`)
	refused(t, f, exitcode.Usage, "names", "ada@example.com", "design")
	refused(t, f, exitcode.Usage, "names", "ada@example.com", "design", "--last-name", "")
	refused(t, f, exitcode.NotFound, "names", "ada@example.com", "sold", "--last-name", "King")
	refused(t, f, exitcode.Forbidden, "names", botID, "--first-name", "Robot")
	assert.Len(t, changes(f), 4)

	runs(t, f, "names", "nina@example.com", "design", "--last-name", "King")
	got = sent(f, http.MethodPatch)
	in = object{}
	require.NoError(t, json.Unmarshal([]byte(got[len(got)-1]), &in))
	assert.Nil(t, in["first_name"], "they have a name of their own there")
}

func TestUsersSignOutAndFactors(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("DELETE /users/"+adaID+"/sessions", 200, object{"ended": 1})
	f.Answer("DELETE /users/"+bobID+"/sessions", 200, object{"ended": 3})
	f.Answer("DELETE /users/{id}/mfa", 204, nil)
	refused(t, f, exitcode.Usage, "sign-out", "bob@example.com")
	refused(t, f, exitcode.Usage, "reset-mfa", "bob@example.com")
	refused(t, f, exitcode.NotFound, "sign-out", "bob@example.com", "x@example.com", "--yes")
	refused(t, f, exitcode.Forbidden, "reset-mfa", "bob@example.com", botID, "--yes")
	assert.Empty(t, changes(f), "nothing done before every user is found and the question answered")
	_, said := runs(t, f, "sign-out", "ada@example.com", "bob@example.com", "--yes")
	assert.Contains(t, said, "ada@example.com signed out: 1 session ended")
	assert.Contains(t, said, "bob@example.com signed out: 3 sessions ended")
	_, said = runs(t, f, "reset-mfa", "bob@example.com", "--yes")
	assert.Contains(t, said, "bob@example.com has no second factor anymore")
	assert.Equal(t, []string{
		"DELETE /users/" + adaID + "/sessions", "DELETE /users/" + bobID + "/sessions",
		"DELETE /users/" + bobID + "/mfa",
	}, changes(f))
}

func TestUsersWorkspaces(t *testing.T) {
	t.Parallel()
	f := instance(t)
	stdout, _ := runs(t, f, "ws", "ada@example.com")
	assert.Contains(t, stdout, "design\tDesign\tadmin\tactive\t2026-12-02")
	stdout, _ = runs(t, f, "workspaces", bobID)
	assert.Contains(t, stdout, "design\tDesign\tmember\tactive\t2026-12-03")
	refused(t, f, exitcode.Usage, "workspaces")
}

func TestUsersCompletion(t *testing.T) {
	t.Parallel()
	f := instance(t)
	for want, args := range map[string][]string{
		"bob@example.com": {"show"},
		"ada@example.com": {"sign-out", "bob@example.com"},
		"design:Design":   {"names", "ada@example.com"},
		"fr_FR":           {"update", "ada@example.com", "--locale"},
		"role":            {"ls", "--sort"},
	} {
		stdout, _ := runs(t, f, append(args, "--generate-shell-completion")...)
		assert.Contains(t, stdout, want, args)
	}
}

// runs runs bp admin users, which must work, and returns its stdout and
// its messages.
func runs(t *testing.T, f *testhelpers.SignedIn, args ...string) (string, string) {
	t.Helper()
	code, stdout, stderr := f.Run(t, append([]string{"adm", "u"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stdout, stderr
}

// refused runs bp admin users, which must fail with code.
func refused(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) {
	t.Helper()
	got, _, stderr := f.Run(t, append([]string{"adm", "u"}, args...)...)
	require.Equal(t, code, got, stderr)
}
