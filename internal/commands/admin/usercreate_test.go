package admin_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
)

const eveID = "0199a000-0000-7000-8000-00000000a012"

func TestUsersCreate(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("POST /users", 201, user(eveID, "eve@example.com", false))
	_, said := runs(t, f, "create", "eve@example.com", "--first-name", "Eve", "--last-name", "Moss",
		"--workspace", "design")
	assert.Contains(t, said, "user eve@example.com created, in Design: the invitation was sent to eve@example.com")
	runs(t, f, "add", "Eve Van Moss <eve@example.com>", "--workspace", "design", "--workspace", "sold",
		"--workspace", designID, "--middle-name", "Ann", "--nickname", "ev", "--title", "Dr", "--locale", "fr_FR",
		"--instance-admin", "--yes")
	got := sent(f, http.MethodPost)
	require.Len(t, got, 2)
	assert.JSONEq(t, `{"email":"eve@example.com","first_name":"Eve","last_name":"Moss","middle_name":null,
		"nickname":null,"title":null,"workspaces":["`+designID+`"]}`, got[0])
	assert.JSONEq(t, `{"email":"eve@example.com","first_name":"Eve","last_name":"Van Moss","middle_name":"Ann",
		"nickname":"ev","title":"Dr","locale":"fr_FR","instance_admin":true,
		"workspaces":["`+designID+`","`+soldID+`"]}`, got[1])
	assert.Equal(t, []string{"POST /users", "POST /users"}, changes(f), "one call does it all")

	who := []string{"create", "Eve Moss <eve@example.com>"}
	refused(t, f, exitcode.Usage, "create")
	refused(t, f, exitcode.Usage, "create", "eve", "--workspace", "design")
	refused(t, f, exitcode.Usage, "create", "eve@example.com", "bob@example.com", "--workspace", "design")
	refused(t, f, exitcode.Usage, "create", "eve@example.com", "--workspace", "design")
	refused(t, f, exitcode.Usage, append(who, "--workspace", "design", "--locale", "xx_XX")...)
	refused(t, f, exitcode.Usage, append(who, "--workspace", "design", "--instance-admin")...)
	refused(t, f, exitcode.NotFound, append(who, "--workspace", "nowhere")...)
	code, _, stderr := f.Run(t, append([]string{"adm", "u"}, who...)...)
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "eve@example.com needs a workspace to be in: give --workspace")
	assert.Len(t, changes(f), 2)
}

func TestUsersCreateWithoutMail(t *testing.T) {
	t.Parallel()
	const link = "https://design.example.com/activate/abc"
	f := instance(t)
	eve := user(eveID, "eve@example.com", false)
	eve["activation_link"] = link
	f.Answer("POST /users", 201, eve)
	_, said := runs(t, f, "create", "Eve Moss <eve@example.com>", "--workspace", "design")
	assert.Contains(t, said, "give eve@example.com this link, to choose a password: "+link)
	assert.Contains(t, said, "user eve@example.com created, in Design")
	assert.NotContains(t, said, "was sent")
	stdout, _ := runs(t, f, "create", "Eve Moss <eve@example.com>", "--workspace", "design", "--json")
	assert.Contains(t, stdout, `"activation_link": "`+link+`"`)
}

func TestUsersCreateRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		status, code int
		answer       object
		want         string
	}{
		{409, exitcode.Conflict, object{"type": "Conflict"}, "bp adm ws members add <workspace> eve@example.com"},
		{
			403, exitcode.Forbidden,
			object{"type": "QuotaReached", "details": []string{"workspace: Design"}}, "workspace: Design",
		},
		{
			422, exitcode.Failure,
			object{"type": "EmailDomainNotAllowed", "details": []string{"workspace: Design"}}, "EmailDomainNotAllowed",
		},
	} {
		f := instance(t)
		f.Answer("POST /users", c.status, c.answer)
		code, _, stderr := f.Run(t, "adm", "u", "create", "Eve Moss <eve@example.com>", "--workspace", "design")
		assert.Equal(t, c.code, code, stderr)
		assert.Contains(t, stderr, c.want)
	}
}
