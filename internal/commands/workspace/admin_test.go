package workspace_test

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/workspace"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	first  = "0199a000-0000-7000-8000-00000000f001"
	second = "0199a000-0000-7000-8000-00000000f002"
	third  = "0199a000-0000-7000-8000-00000000f003"

	day = "2026-12-01T10:00:00Z"

	png = "\x89PNG\r\n\x1a\nrest"
)

type object = map[string]any

func TestShow(t *testing.T) {
	t.Parallel()
	f := admin(t)
	f.Answer("GET /workspaces/{id}", 200, team())
	f.Answer("GET /workspaces/plan", 200, object{
		"plan": object{"name": "Standard"},
		"features": []any{
			object{"key": "sso", "title": "Single sign-on", "included": false},
			object{"key": "calls", "title": "Calls", "included": true},
		},
		"limits": []any{},
		"quotas": []any{
			object{"key": "users", "title": "Members", "unit": "count", "limit": 50, "used": 12},
			object{"key": "storage", "title": "Storage", "unit": "bytes", "used": 2048},
			object{"key": "call_time", "title": "Call time", "unit": "seconds", "limit": 7200, "used": 90},
			object{"key": "call_participants", "title": "People in a call", "unit": "count", "limit": 8},
		},
	})
	stdout := ok(t, f, "", "show")
	for _, want := range []string{
		"https://team.example.com", "read-only", "Standard", "Single sign-on", "12 of 50", "2.0 KB, no limit",
		"1m30s of 2h0m0s", "8 at most",
	} {
		assert.Contains(t, stdout, want)
	}
	assert.Equal(t, "/workspaces/"+testhelpers.TeamID, f.Calls()[0].Path)
}

// Who isn't an admin sees the workspace, not its plan.
func TestShowMember(t *testing.T) {
	t.Parallel()
	f := admin(t)
	f.Answer("GET /workspaces/{id}", 200, team())
	f.Answer("GET /workspaces/plan", 403, object{"type": "Forbidden", "message": "admins only"})
	var out object
	require.NoError(t, json.Unmarshal([]byte(ok(t, f, "", "show", "--json")), &out))
	assert.Nil(t, out["plan"])
	assert.NotNil(t, out["workspace"])
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := admin(t)
	f.Answer("PATCH /workspaces", 200, team())
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "update"), "--name")
	ok(t, f, "", "update", "--name", "Team")
	ok(t, f, "", "update", "--description", "")
	assert.Equal(t, []object{{"name": "Team"}, {"description": ""}}, sent(f, http.MethodPatch))
}

func TestSettings(t *testing.T) {
	t.Parallel()
	f := admin(t)
	excluded := 0
	answerSettings(f, &excluded)
	stdout := ok(t, f, "", "settings", "ls")
	assert.Contains(t, stdout, "calls.enabled")
	assert.Less(t, strings.Index(stdout, "auth."), strings.Index(stdout, "calls."), "by name")
	assert.NotContains(t, ok(t, f, "", "settings", "ls", "--changed"), "calls.enabled")
	assert.NotContains(t, ok(t, f, "", "settings", "ls", "--category", "auth"), "calls.enabled")

	assert.Equal(t, "on\n", ok(t, f, "", "settings", "get", "calls.enabled"))
	fails(t, f, exitcode.NotFound, "", "settings", "get", "calls.none")

	for _, args := range [][]string{
		{"calls.enabled", "maybe"}, {"chats.group.max_members", "many"}, {"chats.group.max_members", "5000"},
		{"calls.quality", "best"}, {"calls.enabled"}, {"calls.enabled", "on", "--default"},
	} {
		fails(t, f, exitcode.Usage, "", append([]string{"settings", "set"}, args...)...)
	}
	assert.Empty(t, sent(f, http.MethodPatch))

	ok(t, f, "", "settings", "set", "calls.enabled", "off")
	ok(t, f, "", "settings", "set", "chats.group.max_members", "80")
	ok(t, f, "", "settings", "set", "calls.quality", "high")
	ok(t, f, "", "settings", "set", "calls.enabled", "--default")
	bodies := settingsSent(f)
	require.Len(t, bodies, 4)
	assert.JSONEq(t, `{"settings":{"calls.enabled":"false"}}`, bodies[0])
	assert.JSONEq(t, `{"settings":{"chats.group.max_members":"80"}}`, bodies[1])
	assert.JSONEq(t, `{"settings":{"calls.quality":"high"}}`, bodies[2])
	assert.JSONEq(t, `{"settings":{"calls.enabled":null}}`, bodies[3], "null gives back the default")

	assert.Contains(t, ok(t, f, "", "settings", "set", "--generate-shell-completion"), "calls.quality:")
	assert.Contains(t, ok(t, f, "", "settings", "set", "calls.quality", "--generate-shell-completion"), "high:Best")
}

// A change that shuts members out asks first.
func TestSettingsShutOut(t *testing.T) {
	t.Parallel()
	f := admin(t)
	excluded := 3
	answerSettings(f, &excluded)
	set := []string{"settings", "set", "auth.allowed_email_domains", "example.com"}
	fails(t, f, exitcode.Usage, "", set...)
	fails(t, f, exitcode.Usage, "", "settings", "set", "chats.private.enabled", "off")
	queries := func() []string {
		var list []string
		for _, c := range f.Calls() {
			if c.Method == http.MethodPatch {
				list = append(list, c.Query)
			}
		}
		return list
	}
	assert.Equal(t, []string{"dry_run=true"}, queries(), "only checked")
	ok(t, f, "", append(set, "--yes")...)
	assert.Equal(t, []string{"dry_run=true", "dry_run=true", ""}, queries())
	excluded = 0
	ok(t, f, "", set...)
}

func TestWorkHours(t *testing.T) {
	t.Parallel()
	f := admin(t)
	hours := object{
		"time_zone": "Europe/Paris", "exempt": []string{first},
		"restrictions": object{"calls": true, "chat": false, "calendar": false},
		"schedule": object{
			"monday": []any{object{"start": "08:00", "end": "12:00"}, object{"start": "14:00", "end": "20:00"}},
			"friday": []any{object{"start": "08:00", "end": "20:00"}},
		},
	}
	f.Answer("GET /workspaces/work-hours", 200, hours)
	f.Answer("PUT /workspaces/work-hours", 200, hours)
	excluded := 0
	answerSettings(f, &excluded)
	stdout := ok(t, f, "", "work-hours", "get")
	for _, want := range []string{"08:00-12:00, 14:00-20:00", "not worked", "Europe/Paris", "Ada Lovelace"} {
		assert.Contains(t, stdout, want)
	}

	fails(t, f, exitcode.Usage, "", "hours", "set")
	for _, wrong := range []string{
		"mon", "mon=", "noday=off", "fri-mon=off", "mon=9-18", "mon=18:00-09:00", "mon=09:00-12:00,11:00-13:00",
		"mon=24:00-24:00", "mon=09:00-25:00",
	} {
		fails(t, f, exitcode.Usage, "", "hours", "set", "--day", wrong)
	}
	assert.Empty(t, sent(f, http.MethodPut))

	ok(t, f, "", "hours", "set", "--day", "tue-wed=9:00-12:00,14:00-24:00", "--day", "Friday=off",
		"--timezone", "Europe/Rome", "--add-exempt", testhelpers.UserID, "--rm-exempt", first)
	put := sent(f, http.MethodPut)
	require.Len(t, put, 1)
	days, _ := put[0]["schedule"].(object)
	afternoon := []any{object{"start": "09:00", "end": "12:00"}, object{"start": "14:00", "end": "24:00"}}
	assert.Equal(t, afternoon, days["tuesday"])
	assert.Equal(t, afternoon, days["wednesday"])
	assert.Empty(t, days["friday"])
	assert.Len(t, days["monday"], 2, "not given, kept")
	assert.Equal(t, []any{testhelpers.UserID}, put[0]["exempt"])
	assert.JSONEq(t, `{"settings":{"workspace.time_zone":"Europe/Rome"}}`, settingsSent(f)[0])
}

func TestActivity(t *testing.T) {
	t.Parallel()
	f := admin(t)
	event := func(kind, target string, more object) object {
		e := object{
			"id":     first,
			"type":   kind,
			"at":     day,
			"target": object{"kind": target, "name": "Notes", "number": 12},
		}
		maps.Copy(e, more)
		return e
	}
	f.Answer("GET /workspaces/activity", 200, object{"list": []any{
		event(
			"task.created",
			"task",
			object{"actor": first, "project": object{"id": second, "name": "Store", "slug": "store"}},
		),
		event("page.published", "document", object{"guest": object{"id": third, "name": "Zoe"}}),
		event("task.completed", "task", object{"actor": first}),
	}})
	stdout := ok(t, f, "", "activity", "--since", "7d")
	for _, want := range []string{"Ada Lovelace", "task created", "#12 Notes", "Store", "Zoe (guest)", "page published"} {
		assert.Contains(t, stdout, want)
	}
	calls := f.Calls()
	assert.Contains(t, calls[0].Query, "since=")
	stdout = ok(t, f, "", "act", "--kind", "task", "--limit", "1")
	assert.Contains(t, stdout, "task created")
	assert.NotContains(t, stdout, "task completed", "the limit counts the events shown")
	assert.NotContains(t, ok(t, f, "", "act", "--kind", "page.published"), "task")
	fails(t, f, exitcode.Usage, "", "act", "--kind", "pag")
	fails(t, f, exitcode.Usage, "", "act", "--since", "whenever")
}

func TestDomains(t *testing.T) {
	t.Parallel()
	f := admin(t)
	domain := object{
		"id": first, "domain": "example.com", "status": "pending", "record_name": "_busypeople.example.com",
		"record_value": "proof-1", "created": day,
	}
	f.Answer("GET /workspaces/domains", 200, object{"list": []any{domain}})
	f.Answer("POST /workspaces/domains", 201, domain)
	f.Answer("POST /workspaces/domains/{id}/verify", 200, domain)
	f.Answer("DELETE /workspaces/domains/{id}", 204, nil)
	assert.Contains(t, ok(t, f, "", "domains", "ls"), "to verify")
	stdout := ok(t, f, "", "domains", "add", "example.com")
	assert.Contains(t, stdout, "_busypeople.example.com")
	assert.Contains(t, stdout, "proof-1")
	ok(t, f, "", "domains", "verify", "example.com")
	fails(t, f, exitcode.NotFound, "", "domains", "verify", "example.org")
	fails(t, f, exitcode.Usage, "", "domains", "rm", "example.com")
	assert.Empty(t, sent(f, http.MethodDelete))
	ok(t, f, "", "domains", "rm", "example.com", "--yes")
	assert.Len(t, sent(f, http.MethodDelete), 1)
	assert.Contains(t, ok(t, f, "", "domains", "rm", "--generate-shell-completion"), "example.com:to verify")
}

func TestEmoji(t *testing.T) {
	t.Parallel()
	f := admin(t)
	emoji := object{"id": first, "shortcode": "party", "file": second, "created_by": first, "created_at": day}
	f.Answer("GET /workspaces/emoji", 200, object{"list": []any{emoji}})
	f.Answer("DELETE /workspaces/emoji/{code}", 204, nil)
	var got, path string
	f.Instance.Handle("PUT /workspaces/emoji/{code}", func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		got, path = string(data), r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(emoji)
	})
	stdout := ok(t, f, "", "emoji", "ls")
	assert.Contains(t, stdout, "party")
	assert.Contains(t, stdout, "Ada Lovelace")
	ok(t, f, png, "emoji", "add", ":party:", "-")
	assert.Equal(t, png, got)
	assert.Equal(t, "/workspaces/emoji/party", path)
	assert.Contains(
		t,
		fails(t, f, exitcode.Usage, png+strings.Repeat("x", 256<<10), "emoji", "add", "big", "-"),
		"256.0 KB",
	)
	fails(t, f, exitcode.Usage, "", "emoji", "add", "party")
	fails(t, f, exitcode.NotFound, "", "emoji", "rm", "none", "--yes")
	fails(t, f, exitcode.Usage, "", "emoji", "rm", "party")
	assert.Empty(t, sent(f, http.MethodDelete))
	ok(t, f, "", "emoji", "rm", ":party:", "--yes")
	assert.Len(t, sent(f, http.MethodDelete), 1)
}

func TestIdentityProviders(t *testing.T) {
	t.Parallel()
	f := admin(t)
	list := []any{oidc(), ldap()}
	f.Answer("GET /workspaces/connections", 200, object{"list": list})
	f.Answer("POST /workspaces/connections", 201, oidc())
	f.Answer("PATCH /workspaces/connections/{id}", 200, oidc())
	f.Answer("DELETE /workspaces/connections/{id}", 204, nil)
	stdout := ok(t, f, "", "idp", "ls")
	assert.Contains(t, stdout, "Example")
	assert.Contains(t, stdout, "not in the workspace's plan")
	stdout = ok(t, f, "", "idp", "show", "example")
	assert.Contains(t, stdout, "https://api.example.com/callback")

	// A configuration, with comments, from a file or stdin.
	config := `{
		// Ours.
		"kind": "oidc", "name": "Other",
		"oidc": {"issuer": "https://id.example.com", "client_id": "bp", "client_secret": "s"},
	}`
	path := filepath.Join(t.TempDir(), "idp.jsonc")
	require.NoError(t, os.WriteFile(path, []byte(config), 0o600))
	ok(t, f, "", "idp", "add", "--file", path)
	ok(t, f, config, "idp", "add", "--file", "-", "--name", "Example", "--enabled", "on")
	posts := sent(f, http.MethodPost)
	require.Len(t, posts, 2)
	assert.Equal(t, "Other", posts[0]["name"])
	assert.Equal(t, "Example", posts[1]["name"], "the flags go first")
	assert.Equal(t, true, posts[1]["enabled"])
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "idp", "add"), "--file")
	fails(t, f, exitcode.Usage, "", "idp", "add", "--file", "-", "--kind", "openid")
	assert.Contains(t, fails(t, f, exitcode.Usage, `{"kind": "oidc", "nam": 1}`, "idp", "add", "--file", "-"), "nam")
	fails(t, f, exitcode.Usage, `[]`, "idp", "add", "--file", "-")

	fails(t, f, exitcode.Usage, "", "idp", "rm", "Example")
	ok(t, f, "", "idp", "rm", "Example", "--yes")
	assert.Len(t, sent(f, http.MethodDelete), 1)
	assert.Contains(t, ok(t, f, "", "idp", "rm", "--generate-shell-completion"), "Example:oidc")
}

func TestIdentityProviderUpdate(t *testing.T) {
	t.Parallel()
	f := admin(t)
	f.Answer("GET /workspaces/connections", 200, object{"list": []any{oidc(), ldap()}})
	f.Answer("PATCH /workspaces/connections/{id}", 200, oidc())
	update := func(stdin string, args ...string) {
		ok(t, f, stdin, append([]string{"idp", "update"}, args...)...)
	}
	fails(t, f, exitcode.Usage, "", "idp", "update", "Example")
	fails(t, f, exitcode.Usage, "", "idp", "update", "Example", "--enabled", "off") // Needs --yes.
	fails(t, f, exitcode.Usage, "", "idp", "update", "Example", "--enabled", "no")
	update("", "Example", "--enabled", "on") // It is on already.
	assert.Empty(t, sent(f, http.MethodPatch))

	update("", "Example", "--enabled", "off", "--yes")
	update("", "Example", "--name", "New")
	// What is the same as now isn't sent.
	same := `{"name": "Directory 2", "ldap": {"url": "ldaps://ldap.example.com", "start_tls": false, ` +
		`"bind_dn": "cn=bp", "base_dn": "dc=example", "user_filter": "(mail={email})", "email_attribute": "mail"}}`
	update(same, "Directory", "--file", "-")
	// A change that would lose the certificate says so.
	changed := strings.Replace(same, "dc=example", "dc=other", 1)
	assert.Contains(t, fails(t, f, exitcode.Usage, changed, "idp", "update", "Directory", "--file", "-"), "ca_cert")
	update(strings.Replace(changed, `"url"`, `"ca_cert": "", "url"`, 1), "Directory", "--file", "-")
	bodies := sent(f, http.MethodPatch)
	require.Len(t, bodies, 4)
	assert.Equal(t, object{"enabled": false}, bodies[0])
	assert.Equal(t, object{"name": "New"}, bodies[1])
	assert.Equal(t, object{"name": "Directory 2"}, bodies[2])
	config, _ := bodies[3]["ldap"].(object)
	assert.Equal(t, "dc=other", config["base_dn"])
	assert.Empty(t, config["ca_cert"])
}

func TestIdentityProviderTest(t *testing.T) {
	t.Parallel()
	f := admin(t)
	f.Answer("GET /workspaces/connections", 200, object{"list": []any{oidc(), ldap()}})
	f.Instance.Handle("POST /workspaces/connections/{id}/test", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Email string `json:"email"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		out := object{"ok": true}
		if in.Email != "" {
			out = object{"ok": false, "error": "user_not_found"}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	fails(t, f, exitcode.Usage, "", "idp", "test", "Example")
	ok(t, f, "", "idp", "test", "Directory")
	assert.Contains(t, fails(t, f, exitcode.Failure, "", "idp", "test", "Directory", "--email", "zoe@example.com"),
		"no user")
}

// The pages to read first are those of bp docs read-first.
func TestReadFirst(t *testing.T) {
	t.Parallel()
	f := admin(t)
	f.Answer("GET /documents/start-here", 200, object{"list": []any{
		object{"id": first, "name": "Welcome", "updated_at": day},
	}})
	assert.Contains(t, ok(t, f, "", "read-first", "ls"), "Welcome")
}

func admin(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, workspace.Command)
	f.Instance.Handle("GET /workspaces/members_batch", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(object{"list": []any{object{
			"user_id": first, "first_name": "Ada", "last_name": "Lovelace", "account": "active", "since": day,
		}}})
	})
	return f
}

// answerSettings serves some settings, and takes changes; excluded are
// the members a change of the domains shuts out.
func answerSettings(f *testhelpers.SignedIn, excluded *int) {
	setting := func(key, kind, value string, more object) object {
		category, _, _ := strings.Cut(key, ".")
		s := object{
			"key": key, "kind": kind, "title": "About " + key, "value": value, "default": value, "customized": false,
			"available": true, "category": category,
		}
		maps.Copy(s, more)
		return s
	}
	domains := setting("auth.allowed_email_domains", "string", "", object{"format": "domains"})
	list := object{
		"categories": []any{object{"key": "calls", "title": "Calls"}},
		"list": []any{
			setting("calls.enabled", "bool", "true", nil),
			setting("calls.quality", "string", "low", object{"values": []any{
				object{"value": "low"}, object{"value": "high", "label": "Best"},
			}}),
			setting("chats.group.max_members", "int", "50", object{"min": 2, "max": 100, "customized": true}),
			setting("chats.private.enabled", "bool", "true", nil),
			domains,
		},
	}
	f.Answer("GET /workspaces/settings", 200, list)
	f.Answer("PATCH /workspaces/settings", 200, list)
	domains["excluded_members"] = excluded
}

// ok runs bp workspace, which must work, and returns its stdout.
func ok(t *testing.T, f *testhelpers.SignedIn, stdin string, args ...string) string {
	t.Helper()
	f.Sys.Stdin = stdin
	code, stdout, stderr := f.Run(t, append([]string{"wsp"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stdout
}

// fails runs bp workspace, which must fail with code, and returns its
// stderr.
func fails(t *testing.T, f *testhelpers.SignedIn, code int, stdin string, args ...string) string {
	t.Helper()
	f.Sys.Stdin = stdin
	got, _, stderr := f.Run(t, append([]string{"wsp"}, args...)...)
	require.Equal(t, code, got, stderr)
	return stderr
}

// sent are the bodies of the requests of method.
func sent(f *testhelpers.SignedIn, method string) []object {
	var list []object
	for _, c := range f.Calls() {
		if c.Method == method {
			list = append(list, c.Body)
		}
	}
	return list
}

// settingsSent are the changes of settings, as sent.
func settingsSent(f *testhelpers.SignedIn) []string {
	var list []string
	for i, c := range f.Calls() {
		if c.Method == http.MethodPatch && c.Path == "/workspaces/settings" {
			list = append(list, f.Bodies()[i])
		}
	}
	return list
}

func team() object {
	return object{
		"id": testhelpers.TeamID, "name": "Team", "description": "Ours", "slug": "team",
		"url": "https://team.example.com", "state": "read_only", "managed": false,
	}
}

func oidc() object {
	return object{
		"id": first, "kind": "oidc", "name": "Example", "enabled": true, "available": true,
		"callback_url": "https://api.example.com/callback", "created": day, "updated": day,
		"oidc": object{
			"issuer": "https://id.example.com", "client_id": "bp", "has_client_secret": true, "email_claim": "email",
		},
	}
}

func ldap() object {
	return object{
		"id": second, "kind": "ldap", "name": "Directory", "enabled": false, "available": false,
		"unavailable_reason": "plan", "callback_url": "", "created": day, "updated": day,
		"ldap": object{
			"url": "ldaps://ldap.example.com", "start_tls": false, "has_ca_cert": true, "bind_dn": "cn=bp",
			"has_bind_password": true, "base_dn": "dc=example", "user_filter": "(mail={email})",
			"email_attribute": "mail",
		},
	}
}
