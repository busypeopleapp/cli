package admin_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/admin"
	"busypeople.tech/cli/internal/commands/me"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	adaID     = "0199a000-0000-7000-8000-00000000a001"
	bobID     = "0199a000-0000-7000-8000-00000000a002"
	designID  = "0199a000-0000-7000-8000-00000000a003"
	oldID     = "0199a000-0000-7000-8000-00000000a004"
	soldID    = "0199a000-0000-7000-8000-00000000a005"
	planID    = "0199a000-0000-7000-8000-00000000a006"
	storageID = "0199a000-0000-7000-8000-00000000a007"
	exportID  = "0199a000-0000-7000-8000-00000000a008"
	goneID    = "0199a000-0000-7000-8000-00000000a009"
	ninaID    = "0199a000-0000-7000-8000-00000000a010"
	botID     = "0199a000-0000-7000-8000-00000000a011"
)

type object = map[string]any

func TestSession(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, admin.Command)
	code, _, stderr := f.Run(t, "admin", "ws", "ls")
	assert.Equal(t, exitcode.Unauthenticated, code)
	assert.Contains(t, stderr, "bp auth instance")
}

func TestList(t *testing.T) {
	t.Parallel()
	f := instance(t)
	assert.Contains(t, ok(t, f, "ls", "des", "ign"), "design\tDesign\tPro\tfiles\tactive")
	assert.Contains(t, ok(t, f, "ls", "--deleted"), "old\tOld\t\t\tdeleted, kept until 2026-12-11",
		"the setting says 10 days")
	var queries []string
	for _, c := range f.Calls() {
		if c.Path == "/workspaces" {
			queries = append(queries, c.Query)
		}
	}
	assert.Equal(t, []string{"name=des%20ign&deleted=false", "deleted=true"}, queries)
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := instance(t)
	for _, ref := range []string{"design", "Design", designID} {
		stdout := ok(t, f, "show", ref)
		for _, want := range []string{designID, "https://design.example.com", "Pro", "files", "active", "fr_FR"} {
			assert.Contains(t, stdout, want, ref)
		}
	}
	for _, ref := range []string{"old", oldID} {
		assert.Contains(t, ok(t, f, "show", ref), "kept until 2026-12-11", ref)
	}
	stdout := ok(t, f, "show", "sold")
	assert.Contains(t, stdout, "outside the instance")
	assert.Contains(t, stdout, "read-only")
	assert.Contains(t, stdout, "none, so no limit")
	assert.NotContains(t, stdout, "no file", "whether files go elsewhere depends on the server")
	fails(t, f, exitcode.NotFound, "show", "nothing")
	fails(t, f, exitcode.NotFound, "show", adaID)
	fails(t, f, exitcode.Usage, "show")
}

func TestCreate(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("POST /workspaces", 201, workspace(designID, "design", "Design"))
	said := says(t, f, "create", "Design")
	assert.Contains(t, said, "workspace Design created: https://design.example.com")
	assert.Contains(t, said, "bp adm ws members add design <user>")
	assert.JSONEq(t, `{"name":"Design","plan":null,"storage":null}`, sent(f, http.MethodPost)[0])

	said = says(t, f, "add", "Design", "--slug", "design", "--description", "Who draws", "--plan", "pro",
		"--storage", "files", "--owner", "ada@example.com")
	assert.Contains(t, said, "with ada@example.com as its admin")
	assert.JSONEq(t, `{"name":"Design","slug":"design","description":"Who draws","plan":"`+planID+
		`","storage":"`+storageID+`"}`, sent(f, http.MethodPost)[1])
	assert.JSONEq(t, `{"first_name":"Ada","last_name":"Lovelace"}`, sent(f, http.MethodPut)[0],
		"the name they have in the instance")
	assert.Equal(t, []string{
		"POST /workspaces", "POST /workspaces",
		"PUT /workspaces/admin/" + designID + "/members/" + adaID,
		"PUT /workspaces/admin/" + designID + "/admins/" + adaID,
	}, changes(f))

	before := len(changes(f))
	fails(t, f, exitcode.Usage, "create")
	fails(t, f, exitcode.Usage, "create", "Two", "names")
	fails(t, f, exitcode.Usage, "create", "Design", "--first-name", "Ada")
	fails(t, f, exitcode.NotFound, "create", "Design", "--plan", "huge")
	fails(t, f, exitcode.NotFound, "create", "Design", "--storage", "nowhere")
	fails(t, f, exitcode.NotFound, "create", "Design", "--owner", "nobody@example.com")
	fails(t, f, exitcode.Usage, "create", "Design", "--owner", "bob@example.com")
	assert.Len(t, changes(f), before, "nothing made before everything is found")
}

func TestCreateNoStorage(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("POST /workspaces", 201, workspace(designID, "design", "Design"))
	said := says(t, f, "create", "Design", "--no-storage", "--owner", "ada@example.com")
	assert.Contains(t, said, "with ada@example.com as its admin")
	assert.JSONEq(t, `{"name":"Design","no_storage":true,"plan":null,"storage":null}`, sent(f, http.MethodPost)[0])

	f = instance(t)
	fails(t, f, exitcode.Usage, "create", "Design", "--no-storage", "--storage", "files")
	f.Answer("POST /workspaces", 422, object{"type": "InvalidRequest", "details": []string{"no_storage: unknown"}})
	code, _, stderr := f.Run(t, "adm", "ws", "create", "Design", "--no-storage", "--owner", "ada@example.com")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "no_storage: unknown")
	assert.Len(t, changes(f), 1, "nothing is created")
}

func TestCreateOwnerRefused(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("POST /workspaces", 201, workspace(designID, "design", "Design"))
	f.Answer("PUT /workspaces/admin/"+designID+"/members/{user}", 422, object{"type": "InvalidRequest"})
	code, _, stderr := f.Run(t, "adm", "ws", "create", "Design", "--owner", "ada@example.com")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "workspace Design created", "it exists all the same")
	assert.Contains(t, stderr, "InvalidRequest")
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("PATCH /workspaces/{id}", 200, workspace(designID, "drawing", "Drawing"))
	assert.Contains(t, says(t, f, "update", "design", "--name", "Drawing", "--slug", "drawing",
		"--description", "Who draws", "--plan", "none"), "Drawing changed")
	says(t, f, "edit", "design", "--plan", "Pro", "--state", "active")
	fails(t, f, exitcode.Usage, "update", "design", "--state", "read-only")
	code, _, stderr := f.Run(t, "--yes", "adm", "ws", "update", "design", "--state", "read-only")
	require.Equal(t, exitcode.OK, code, stderr)
	got := sent(f, http.MethodPatch)
	require.Len(t, got, 3, "read-only asks first")
	assert.JSONEq(t, `{"name":"Drawing","slug":"drawing","description":"Who draws","remove_plan":true,
		"plan":null,"storage":null}`, got[0])
	assert.JSONEq(t, `{"description":null,"plan":"`+planID+`","state":"active","storage":null}`, got[1])
	assert.JSONEq(t, `{"description":null,"state":"read_only","plan":null,"storage":null}`, got[2])

	fails(t, f, exitcode.Usage, "update", "design")
	fails(t, f, exitcode.Usage, "update", "design", "--name", "")
	fails(t, f, exitcode.Usage, "update", "design", "--state", "closed")
	fails(t, f, exitcode.Conflict, "update", "design", "--storage", "files")
	fails(t, f, exitcode.Forbidden, "update", "sold", "--name", "Mine")
	fails(t, f, exitcode.NotFound, "update", "old", "--name", "New")
	assert.Len(t, sent(f, http.MethodPatch), 3)
}

func TestLocale(t *testing.T) {
	t.Parallel()
	f := instance(t)
	made := workspace(designID, "design", "Design")
	made["locale"] = "fr_FR"
	f.Answer("POST /workspaces", 201, made)
	f.Answer("PATCH /workspaces/{id}", 200, made)
	assert.Contains(t, ok(t, f, "create", "Design", "--locale", "fr_FR", "--json"), `"locale"`)
	assert.JSONEq(t, `{"name":"Design","locale":"fr_FR","plan":null,"storage":null}`, sent(f, http.MethodPost)[0])
	assert.Contains(t, says(t, f, "update", "design", "--locale", "en_US"), "Design changed")
	assert.JSONEq(t, `{"description":null,"locale":"en_US","plan":null,"storage":null}`, sent(f, http.MethodPatch)[0])

	before := len(changes(f))
	for _, locale := range []string{"", "xx_XX"} {
		fails(t, f, exitcode.Usage, "create", "Design", "--locale", locale)
		fails(t, f, exitcode.Usage, "update", "design", "--locale", locale)
	}
	assert.Len(t, changes(f), before)
}

func TestEmptyDescription(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("PATCH /workspaces/{id}", 200, workspace(designID, "design", "Design"))
	assert.Contains(t, says(t, f, "update", "design", "--description", ""), "Design changed")
	assert.JSONEq(t, `{"description":"","plan":null,"storage":null}`, sent(f, http.MethodPatch)[0])
}

func TestDeleteRestore(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("DELETE /workspaces/{id}", 204, nil)
	f.Answer("POST /workspaces/{id}/restore", 200, workspace(oldID, "old", "Old"))
	fails(t, f, exitcode.Usage, "rm", "design")
	fails(t, f, exitcode.NotFound, "rm", "design", "nothing", "--yes")
	fails(t, f, exitcode.Forbidden, "rm", "design", "sold", "--yes")
	fails(t, f, exitcode.NotFound, "restore", "design")
	assert.Empty(t, changes(f), "nothing done before every workspace is found and the question answered")
	assert.Contains(t, says(t, f, "delete", "design", "--yes"), "bp adm ws restore design")
	assert.Contains(t, says(t, f, "restore", "old"), "workspace Old is back: https://old.example.com")
	assert.Equal(t, []string{
		"DELETE /workspaces/" + designID, "POST /workspaces/" + oldID + "/restore",
	}, changes(f))
}

func TestMembers(t *testing.T) {
	t.Parallel()
	f := instance(t)
	stdout := ok(t, f, "members", "ls", "design")
	assert.Contains(t, stdout, "ada@example.com\tadmin\tactive\t2026-12-02")
	assert.Contains(t, stdout, "bob@example.com\tmember\tno password\t2026-12-03")
	assert.Contains(t, stdout, "nina@example.com\tmember\tinvited\t2026-12-04")
	assert.NotContains(t, stdout, "a.gone@example.com", "the server lists who left too")
	before := len(f.Calls())
	stdout = ok(t, f, "members", "ls", "design", "-L", "2")
	assert.Contains(t, stdout, "ada@example.com")
	assert.NotContains(t, stdout, "bob@example.com", "nobody more is read for those who left")
	read := 0
	for _, c := range f.Calls()[before:] {
		if strings.HasPrefix(c.Path, "/users/") {
			read++
		}
	}
	assert.Equal(t, 2, read)
	var out []struct {
		Email      string `json:"email"`
		Membership struct {
			IsAdmin bool `json:"is_admin"`
		} `json:"membership"`
	}
	require.NoError(t, json.Unmarshal([]byte(ok(t, f, "members", "ls", "design", "--json")), &out))
	require.Len(t, out, 3)
	assert.True(t, out[0].Membership.IsAdmin)

	assert.Contains(t, says(t, f, "members", "add", "design", "ada@example.com"),
		"ada@example.com is in Design, as Ada Lovelace")
	assert.Contains(t, says(t, f, "members", "add", "design", "nina@example.com"),
		"nina@example.com is in Design, as Nina Martin", "the name they have there")
	says(t, f, "mb", "add", "design", bobID, "--first-name", "Bob", "--last-name", "Martin")
	assert.JSONEq(t, `{"first_name":"Bob","last_name":"Martin"}`, sent(f, http.MethodPut)[2])
	assert.Contains(t, says(t, f, "members", "rm", "design", "ada@example.com", "bob@example.com", "--yes"),
		"bob@example.com removed from Design")
	assert.Contains(t, says(t, f, "admins", "grant", "design", "bob@example.com"),
		"bob@example.com is an admin of Design")
	assert.Contains(t, says(t, f, "admins", "revoke", "design", "bob@example.com"), "no longer an admin")
	path := "/workspaces/admin/" + designID
	assert.Equal(t, []string{
		"PUT " + path + "/members/" + adaID, "PUT " + path + "/members/" + ninaID, "PUT " + path + "/members/" + bobID,
		"DELETE " + path + "/members/" + adaID, "DELETE " + path + "/members/" + bobID,
		"PUT " + path + "/admins/" + bobID, "DELETE " + path + "/admins/" + bobID,
	}, changes(f))

	fails(t, f, exitcode.Usage, "members", "add", "design")
	fails(t, f, exitcode.Usage, "members", "add", "design", "bob@example.com")
	fails(t, f, exitcode.Usage, "members", "rm", "design", "ada@example.com")
	fails(t, f, exitcode.NotFound, "admins", "grant", "design", "ada")
	assert.Len(t, changes(f), 7)
}

func TestResendInvitation(t *testing.T) {
	t.Parallel()
	const link = "https://design.example.com/activate/abc"
	f := instance(t)
	path := "/workspaces/admin/" + designID + "/members/"
	f.Answer("POST "+path+ninaID+"/invitation", 200, object{"activation_link": nil})
	f.Answer("POST "+path+bobID+"/invitation", 200, object{"activation_link": link})
	f.Answer("POST "+path+adaID+"/invitation", 409, object{"message": "this member already chose a password"})
	assert.Contains(t, says(t, f, "members", "resend", "design", "nina@example.com"),
		"invitation sent again to nina@example.com")
	said := says(t, f, "members", "resend", "design", "nina@example.com", "bob@example.com")
	assert.Contains(t, said, "give bob@example.com this link, to choose a password: "+link)
	assert.Contains(t, said, "bob@example.com has a new link")
	assert.Contains(t, ok(t, f, "members", "resend", "design", "bob@example.com", "--json"),
		`"activation_link": "`+link+`"`)
	fails(t, f, exitcode.Conflict, "members", "resend", "design", "ada@example.com")
	assert.Equal(t, []string{
		"POST " + path + ninaID + "/invitation", "POST " + path + ninaID + "/invitation",
		"POST " + path + bobID + "/invitation", "POST " + path + bobID + "/invitation",
		"POST " + path + adaID + "/invitation",
	}, changes(f))
	fails(t, f, exitcode.Usage, "members", "resend", "design")
	fails(t, f, exitcode.NotFound, "members", "resend", "design", "nina@example.com", "x@example.com")
	assert.Len(t, changes(f), 5, "nothing sent before everyone is found")
}

func TestEraseMember(t *testing.T) {
	t.Parallel()
	f := instance(t)
	f.Answer("DELETE /workspaces/admin/{id}/members/{user}/data", 204, nil)
	fails(t, f, exitcode.Usage, "erase-member", "design", "ada@example.com")
	fails(t, f, exitcode.Usage, "erase-member", "design", "ada@example.com", "--yes")
	fails(t, f, exitcode.Usage, "erase-member", "design", "ada@example.com", "--yes", "--confirm", "bob@example.com")
	fails(t, f, exitcode.Usage, "erase-member", "design", "ada@example.com", "bob@example.com", "--yes")
	assert.Empty(t, changes(f), "never without the question and the email")
	assert.Contains(t, says(t, f, "erase-member", "design", "ada@example.com", "--yes", "--confirm", "Ada@example.com"),
		"ada@example.com left Design")
	assert.Equal(t, []string{"DELETE /workspaces/admin/" + designID + "/members/" + adaID + "/data"}, changes(f))
}

func TestExportMember(t *testing.T) {
	t.Parallel()
	f := instance(t, me.Command)
	started := object{
		"id": exportID, "workspace": designID, "workspace_name": "Design", "user": adaID, "status": "pending",
		"requested_at": "2026-12-05T10:00:00Z",
	}
	f.Answer("POST /exports/admin/{id}/members/{user}", 201, started)
	f.Answer("GET /exports", 200, object{"list": []object{started}})
	fails(t, f, exitcode.Usage, "export-member", "design", "ada@example.com")
	assert.Contains(t, says(t, f, "export-member", "design", "ada@example.com", "--yes"),
		"bp -w admin.example.com me export download "+exportID)
	// What it says to run works with the admin session.
	code, stdout, stderr := f.Run(t, "-w", "admin.example.com", "me", "export", "ls")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, exportID)
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := instance(t)
	for want, args := range map[string][]string{
		"design:Design":     {"show"},
		"old:Old":           {"restore"},
		"bob@example.com":   {"members", "rm", "design"},
		"nina@example.com":  {"members", "resend", "design"},
		"ada@example.com":   {"members", "add", "design"},
		"Pro":               {"update", "design", "--plan"},
		"none":              {"update", "design", "--plan"},
		"files":             {"create", "New", "--storage"},
		"read-only":         {"update", "design", "--state"},
		"fr_FR":             {"update", "design", "--locale"},
		"en_US":             {"create", "New", "--locale"},
		"ada@example.com\n": {"create", "New", "--owner"},
	} {
		assert.Contains(t, ok(t, f, append(args, "--generate-shell-completion")...), want, args)
	}
	stdout := ok(t, f, "rm", "--generate-shell-completion")
	assert.NotContains(t, stdout, "old:Old", "it is deleted already")
}

func workspace(id, slug, name string) object {
	return object{
		"id": id, "slug": slug, "name": name, "description": "", "url": "https://" + slug + ".example.com",
		"plan": nil, "storage": nil, "deleted_at": nil, "state": "active", "managed": false,
	}
}

func user(id, email string, password bool) object {
	return object{
		"id": id, "email": email, "kind": "person", "active": true, "password": password, "instance_admin": false,
		"locale": "en_US", "created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}
}

// proPlan is a plan a workspace has, and managedPlan one managed elsewhere.
func proPlan() object {
	return object{
		"id": planID, "name": "Pro", "description": "For teams", "users": 50, "storage": 10 << 30, "messages": nil,
		"projects": 0, "documents": nil, "call_participants": 8, "call_hours": nil, "managed": false, "workspaces": 1,
		"features": []string{"chats"}, "limits": object{"message_files": 5},
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z",
	}
}

func managedPlan() object {
	p := proPlan()
	maps.Copy(p, object{"id": soldID, "name": "Team plan", "managed": true, "features": []string{}, "limits": object{}})
	return p
}

// instance is the administration of an instance with three workspaces:
// Design, with ada, its admin, and bob; Old, deleted; and Sold, managed
// elsewhere. Only the list gives their language, as the server does. ada, an administrator of the instance, has a name in it, bob
// none; gone left Design, nina is invited, and a bot deploys. The user of
// the session is none of them.
func instance(t *testing.T, more ...app.CommandFunc) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, append([]app.CommandFunc{admin.Command}, more...)...)
	f.Instance.InstanceAdmin = true
	code, _, stderr := f.Run(t, "auth", "instance", "http://example.com")
	require.Equal(t, exitcode.OK, code, stderr)

	design, old, sold := workspace(designID, "design", "Design"), workspace(oldID, "old", "Old"),
		workspace(soldID, "sold", "Sold")
	design["plan"], design["storage"] = planID, storageID
	byID := maps.Clone(design)
	design["locale"] = "fr_FR"
	old["deleted_at"] = "2026-12-01T10:00:00Z"
	sold["managed"], sold["state"] = true, "read_only"
	inUse, deleted := object{"list": []object{design, sold}}, object{"list": []object{old}}
	f.Answer("GET /workspaces", 200, func(r *http.Request) any {
		switch r.URL.Query().Get("deleted") {
		case "true":
			return deleted
		case "false":
			return inUse
		default:
			return object{"list": []object{design, sold, old}}
		}
	})
	f.Answer("GET /workspaces/{id}", 404, object{"type": "NotFound"})
	f.Answer("GET /workspaces/"+designID, 200, byID)
	f.Answer("GET /plans", 200, object{"list": []object{proPlan(), managedPlan()}})
	f.Answer("GET /plans/features", 200, object{"list": []object{
		{"key": "chats", "title": "Chats"}, {"key": "guests", "title": "Guests", "description": "People from outside"},
	}})
	f.Answer("GET /plans/limits", 200, object{"list": []object{
		{"key": "message_files", "title": "Files in a message"}, {"key": "sync_months", "title": "Months to sync"},
	}})
	f.Answer("GET /storages", 200, object{"list": []object{bucket(""), files()}})
	f.Answer("GET /settings/{key}", 404, object{"type": "NotFound"})
	f.Answer("GET /settings/workspaces.workspaces.purge_days", 200, object{"value": "10"})
	ada, bob := user(adaID, "ada@example.com", true), user(bobID, "bob@example.com", false)
	nina, bot := user(ninaID, "nina@example.com", false), user(botID, "deploy@example.com", false)
	ada["instance_admin"], nina["active"], bot["kind"] = true, false, "bot"
	nina["time_zone"] = "Europe/Paris"
	f.Answer("GET /users", 200, func(r *http.Request) any {
		if r.URL.Query().Get("bots") == "true" {
			return object{"list": []object{bot}}
		}
		list := []object{user(goneID, "a.gone@example.com", true), ada, bob, nina}
		var start, end int
		if _, err := fmt.Sscanf(r.Header.Get("Range"), "items=%d-%d", &start, &end); err == nil {
			list = list[min(start, len(list)):min(end+1, len(list))]
		}
		return object{"list": list}
	})
	mine := user(testhelpers.UserID, "me@example.com", true)
	mine["instance_admin"] = true
	for id, u := range map[string]object{testhelpers.UserID: mine, ninaID: nina, botID: bot} {
		details := object{"names": object{}, "workspaces": object{}, "mfa_enabled": false}
		if id == ninaID {
			details["workspaces"] = object{designID: "design"}
			details["names"] = object{designID: object{
				"title": "Dr", "first_name": "Nina", "last_name": "Martin", "nickname": "nin",
			}}
		}
		maps.Copy(details, u)
		f.Answer("GET /users/"+id, 200, details)
	}
	for _, id := range []string{goneID, botID, testhelpers.UserID} {
		f.Answer("GET /users/"+id+"/workspaces", 200, object{"memberships": []object{}})
	}
	f.Answer("GET /users/"+ninaID+"/workspaces", 200, object{"memberships": []object{{
		"id": designID, "slug": "design", "name": "Design", "url": "https://design.example.com",
		"state": "active", "is_admin": false, "since": "2026-12-04T10:00:00Z",
	}}})
	for id, u := range map[string]object{adaID: ada, bobID: bob} {
		details := object{"names": object{}, "workspaces": object{designID: "design"}, "mfa_enabled": false}
		since := "2026-12-03T10:00:00Z"
		if id == adaID {
			details["names"] = object{"": object{"first_name": "Ada", "last_name": "Lovelace"}}
			since = "2026-12-02T10:00:00Z"
		}
		maps.Copy(details, u)
		f.Answer("GET /users/"+id, 200, details)
		f.Answer("GET /users/"+id+"/workspaces", 200, object{"memberships": []object{{
			"id": designID, "slug": "design", "name": "Design", "url": "https://design.example.com",
			"state": "active", "is_admin": id == adaID, "since": since,
		}}})
	}
	f.Answer("PUT /workspaces/admin/{id}/members/{user}", 204, nil)
	f.Answer("DELETE /workspaces/admin/{id}/members/{user}", 204, nil)
	f.Answer("PUT /workspaces/admin/{id}/admins/{user}", 204, nil)
	f.Answer("DELETE /workspaces/admin/{id}/admins/{user}", 204, nil)
	return f
}

// ok runs bp admin workspaces, which must work, and returns its stdout.
func ok(t *testing.T, f *testhelpers.SignedIn, args ...string) string {
	t.Helper()
	code, stdout, stderr := f.Run(t, append([]string{"adm", "ws"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stdout
}

// says runs bp admin workspaces, which must work, and returns its
// messages.
func says(t *testing.T, f *testhelpers.SignedIn, args ...string) string {
	t.Helper()
	code, _, stderr := f.Run(t, append([]string{"adm", "ws"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stderr
}

// fails runs bp admin workspaces, which must fail with code.
func fails(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) {
	t.Helper()
	got, _, stderr := f.Run(t, append([]string{"adm", "ws"}, args...)...)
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
