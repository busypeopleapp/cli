package me_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/me"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	first  = "0199a000-0000-7000-8000-00000000f001"
	second = "0199a000-0000-7000-8000-00000000f002"
	third  = "0199a000-0000-7000-8000-00000000f003"

	day = "2026-12-01T10:00:00Z"

	// png is the start of a PNG file.
	png = "\x89PNG\r\n\x1a\nrest"

	recovery = "aaaa-bbbb\ncccc-dddd\n"
)

type object = map[string]any

func TestShow(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /users/me/mfa", 200, factors())
	stdout, _ := ok(t, f, "")
	for _, want := range []string{"Ada Lovelace", "ada@example.com", "Team (team.example.com)", "Engineer", "7 recovery codes"} {
		assert.Contains(t, stdout, want)
	}
	var p struct {
		User   object `json:"user"`
		Member object `json:"member"`
		MFA    object `json:"mfa"`
	}
	stdout, _ = ok(t, f, "", "--json")
	require.NoError(t, json.Unmarshal([]byte(stdout), &p))
	assert.Equal(t, testhelpers.UserID, p.User["id"])
	assert.Equal(t, "Engineer", p.Member["position"])
	assert.InDelta(t, 7, p.MFA["recovery_codes_left"], 0)
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "nobody"), "nobody")
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PATCH /users/me", 200, object{
		"id": testhelpers.UserID, "email": "ada@example.com", "locale": "fr_FR", "kind": "person",
		"created_at": day, "updated_at": day, "active": true, "password": true,
	})
	f.Answer("PATCH /workspaces/members/me", 200, member())
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "update"), "--position")
	assert.Empty(t, f.Calls())

	// Each flag changes only its own field, and the empty time zone is null.
	ok(t, f, "", "update", "--locale", "fr_FR")
	ok(t, f, "", "update", "--timezone", "")
	ok(t, f, "", "update", "--timezone", "Europe/Paris")
	ok(t, f, "", "update", "--position", "")
	bodies := f.Bodies()
	require.Len(t, bodies, 4)
	assert.JSONEq(t, `{"locale":"fr_FR"}`, bodies[0])
	assert.JSONEq(t, `{"time_zone":null}`, bodies[1])
	assert.JSONEq(t, `{"time_zone":"Europe/Paris"}`, bodies[2])
	assert.Equal(t, object{"position": ""}, f.Calls()[3].Body)

	stdout, _ := ok(t, f, "", "update", "--position", "Engineer", "--locale", "fr_FR", "--json")
	var out map[string]object
	require.NoError(t, json.Unmarshal([]byte(stdout), &out))
	assert.Equal(t, "fr_FR", out["user"]["locale"])
	assert.Equal(t, "Engineer", out["member"]["position"])
}

func TestPicture(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	var types, bodies []string
	f.Instance.Handle("PUT /workspaces/members/me/picture", func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		types, bodies = append(types, r.Header.Get("Content-Type")), append(bodies, string(data))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(member())
	})
	f.Answer("DELETE /workspaces/members/me/picture", 204, nil)
	path := filepath.Join(t.TempDir(), "me.png")
	require.NoError(t, os.WriteFile(path, []byte(png), 0o600))
	ok(t, f, "", "picture", "set", path)
	ok(t, f, png, "picture", "set", "-")
	assert.Equal(t, []string{"image/png", "image/png"}, types)
	assert.Equal(t, []string{png, png}, bodies)

	assert.Contains(t, fails(t, f, exitcode.Usage, "text", "picture", "set", "-"), "not a picture")
	assert.Contains(t, fails(t, f, exitcode.Usage, png+strings.Repeat("x", 5<<20), "picture", "set", "-"), "too large")
	fails(t, f, exitcode.Usage, "", "picture", "set", path+".none")
	fails(t, f, exitcode.Usage, "", "picture", "set")
	assert.Len(t, bodies, 2)

	fails(t, f, exitcode.Usage, "", "picture", "rm")
	assert.Empty(t, f.Calls())
	ok(t, f, "", "picture", "rm", "--yes")
	assert.Len(t, f.Calls(), 1)
}

func TestPassword(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("PATCH /users/me/password", 204, nil)
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "password"), "--stdin")
	assert.Contains(t, fails(t, f, exitcode.Usage, "old\n", "password", "--stdin"), "two lines")
	fails(t, f, exitcode.Usage, "old\nnew\nmore\n", "password", "--stdin")
	assert.Empty(t, f.Calls())
	_, stderr := ok(t, f, "old one\nnew one\n", "password", "--stdin")
	assert.Contains(t, stderr, "password changed")
	ok(t, f, "old one\r\nnew one\r\n", "password", "--stdin", "--keep-sessions")

	f.Instance.NoPassword = true
	assert.Contains(t, fails(t, f, exitcode.Usage, "old\nnew\n", "password", "--stdin"), "alone")
	_, stderr = ok(t, f, "new one\n", "password", "--stdin")
	assert.Contains(t, stderr, "password set")
	bodies := f.Bodies()
	require.Len(t, bodies, 3)
	assert.JSONEq(t, `{"current_password":"old one","password":"new one","sign_out_other_sessions":true}`, bodies[0])
	assert.JSONEq(t, `{"current_password":"old one","password":"new one","sign_out_other_sessions":false}`, bodies[1])
	assert.JSONEq(t, `{"password":"new one","sign_out_other_sessions":true}`, bodies[2])
}

func TestConfirm(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /sessions/reauth", 200, object{})
	ok(t, f, "my password\n", "confirm", "--stdin")
	ok(t, f, "", "confirm", "--code", "123456")
	var link string
	browser := f.Sys.OpenURL
	f.Sys.OpenURL = func(l string) error { link = l; return browser(l) }
	ok(t, f, "", "confirm")
	u, err := url.Parse(link)
	require.NoError(t, err)
	assert.Equal(t, "reauth", u.Query().Get("intent"))
	link = ""
	_, stderr := ok(t, f, "AAAA-BBBB-CCCC\n", "confirm", "--no-browser")
	assert.Contains(t, stderr, "intent=reauth")
	assert.Empty(t, link, "no browser opened")
	fails(t, f, exitcode.Failure, "", "confirm", "--no-browser")

	calls := f.Calls()
	require.Len(t, calls, 4)
	assert.Equal(t, object{"password": "my password"}, calls[0].Body)
	assert.Equal(t, object{"code": "123456"}, calls[1].Body)
	assert.NotEmpty(t, calls[2].Body["code"])
	assert.NotEmpty(t, calls[2].Body["code_verifier"])
	assert.Equal(t, "AAAA-BBBB-CCCC", calls[3].Body["code"])
}

// A wrong password is a 401, which must not pass for an ended session.
func TestConfirmWrong(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /sessions/reauth", 401, object{"type": "BadAuthentication", "message": "no"})
	stderr := fails(t, f, exitcode.Forbidden, "wrong\n", "confirm", "--stdin")
	assert.Contains(t, stderr, "nothing was confirmed")
	assert.NotContains(t, stderr, "auth ws")
	assert.Len(t, f.Instance.Sessions(), 1)
}

// Without a terminal, a change that needs a recent sign-in tells how to
// get one, and is not made.
func TestRecent(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	refused := object{"type": "RecentAuthRequired", "message": "sign in again"}
	f.Answer("GET /users/me/mfa", 200, factors())
	f.Answer("GET /users/me/identities", 200, identities())
	for _, pattern := range []string{
		"DELETE /users/me/sessions", "PATCH /users/me/password", "POST /users/me/mfa/totp",
		"POST /users/me/mfa/recovery-codes", "DELETE /users/me/mfa/{id}", "DELETE /users/me/identities/{id}",
	} {
		f.Answer(pattern, 403, refused)
	}
	for _, args := range [][]string{
		{"sessions", "end-others", "--yes"},
		{"password", "--stdin"},
		{"mfa", "totp"},
		{"mfa", "recovery-codes", "--yes"},
		{"mfa", "rm", "Phone", "--yes"},
		{"identities", "unlink", "Google", "--yes"},
	} {
		assert.Contains(t, fails(t, f, exitcode.Forbidden, "old\nnew\n", args...), "bp me confirm", args)
	}
}

// sentDevice is the X-BusyPeople-Device of the last request.
type sentDevice struct {
	next http.RoundTripper
	last string
}

func (s *sentDevice) RoundTrip(req *http.Request) (*http.Response, error) {
	s.last = req.Header.Get("X-Busypeople-Device")
	return s.next.RoundTrip(req)
}

func TestSessionDevice(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /users/me/sessions", 200, object{"list": []any{}})
	sent := &sentDevice{next: f.Sys.Transport}
	f.Sys.Transport = sent
	_, stderr := ok(t, f, "", "sessions", "ls", "--device-name", "Ada’s MacBook Pro", "--verbose")
	assert.Equal(t, "Ada%E2%80%99s%20MacBook%20Pro", sent.last)
	assert.NotContains(t, stderr, "MacBook", "never logged")
	ok(t, f, "", "sessions", "ls", "--device-name", "none")
	assert.Empty(t, sent.last)
}

func TestSessions(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	named := userSession(first, "cli", true)
	named["os"], named["device_name"] = "macOS", "Ada’s laptop"
	f.Answer("GET /users/me/sessions", 200, object{"list": []any{
		named, userSession(second, "web", false), userSession(third, "mobile", false),
	}})
	f.Answer("DELETE /users/me/sessions/{id}", 204, nil)
	f.Answer("DELETE /users/me/sessions", 200, object{"ended": 2})
	stdout, _ := ok(t, f, "", "sessions", "ls")
	assert.Contains(t, stdout, "\tmacOS · Ada’s laptop\t")
	assert.Contains(t, stdout, "web 1.0\t\t", "no device name")
	assert.Contains(t, stdout, "Paris, FR")

	assert.Contains(t, fails(t, f, exitcode.Usage, "", "ss", "end", first, "--yes"), "bp auth logout")
	fails(t, f, exitcode.NotFound, "", "ss", "end", "0199a000-0000-7000-8000-00000000ffff", "--yes")
	fails(t, f, exitcode.Usage, "", "ss", "end", second)
	fails(t, f, exitcode.Usage, "", "ss", "end-others")
	assert.Zero(t, deletes(f))
	ok(t, f, "", "ss", "end", second, "--yes")
	_, stderr := ok(t, f, "", "ss", "end-others", "--yes")
	assert.Contains(t, stderr, "2 sessions ended")
	assert.Equal(t, 2, deletes(f))

	stdout, _ = ok(t, f, "", "sessions", "end", "--generate-shell-completion")
	assert.Contains(t, stdout, second)
	assert.NotContains(t, stdout, first, "not the current one")
}

func TestMFA(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /users/me/mfa", 200, factors())
	f.Answer("DELETE /users/me/mfa/{id}", 204, nil)
	f.Answer("DELETE /users/me/trusted-browsers/{id}", 204, nil)
	f.Answer("POST /users/me/mfa/recovery-codes", 201, object{"recovery_codes": []string{"aaaa-bbbb", "cccc-dddd"}})
	stdout, _ := ok(t, f, "", "mfa", "ls")
	for _, want := range []string{"Phone", "authenticator app", "Firefox on Linux", "trusted browser"} {
		assert.Contains(t, stdout, want)
	}
	fails(t, f, exitcode.Usage, "", "mfa", "rm", "Phone")
	fails(t, f, exitcode.NotFound, "", "mfa", "rm", "Tablet", "--yes")
	ok(t, f, "", "mfa", "rm", "phone", "--yes")
	ok(t, f, "", "mfa", "rm", second, "--yes")
	var paths []string
	for _, c := range f.Calls() {
		if c.Method == http.MethodDelete {
			paths = append(paths, c.Path)
		}
	}
	assert.Equal(t, []string{"/users/me/mfa/" + first, "/users/me/trusted-browsers/" + second}, paths)

	fails(t, f, exitcode.Usage, "", "mfa", "codes")
	stdout, stderr := ok(t, f, "", "mfa", "codes", "--yes")
	assert.Equal(t, recovery, stdout, "only the codes, to keep them in a file")
	assert.Contains(t, stderr, "shown only now")
	stdout, _ = ok(t, f, "", "mfa", "rm", "--generate-shell-completion")
	assert.Contains(t, stdout, "Phone:authenticator app")
}

func TestTOTP(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /users/me/mfa/totp", 200, object{
		"ceremony": "C1", "secret": "SECRETKEY", "uri": "otpauth://totp/x?secret=SECRETKEY", "expires": day,
	})
	f.Answer("POST /users/me/mfa/totp/confirm", 201, object{
		"factor":         object{"id": first, "kind": "totp", "name": "Phone", "created": day},
		"recovery_codes": []string{"aaaa-bbbb", "cccc-dddd"},
	})
	stdout, stderr := ok(t, f, "123 456\n", "mfa", "totp", "--name", "Phone")
	assert.Equal(t, recovery, stdout)
	assert.Contains(t, stderr, "Key: SECRETKEY")
	calls := f.Calls()
	assert.Equal(t, object{"ceremony": "C1", "code": "123456", "name": "Phone"}, calls[len(calls)-1].Body)
	fails(t, f, exitcode.Failure, "", "mfa", "totp")
}

func TestTOTPWrongCode(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer(
		"POST /users/me/mfa/totp",
		200,
		object{"ceremony": "C1", "secret": "S", "uri": "otpauth://x", "expires": day},
	)
	f.Answer("POST /users/me/mfa/totp/confirm", 401, object{"type": "MfaInvalid", "message": "no"})
	assert.Contains(t, fails(t, f, exitcode.Failure, "000000\n", "mfa", "totp"), "nothing was added")
}

func TestIdentities(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /users/me/identities", 200, identities())
	f.Answer("DELETE /users/me/identities/{id}", 204, nil)
	stdout, _ := ok(t, f, "", "identities", "ls")
	assert.Contains(t, stdout, "Google")
	assert.Contains(t, stdout, "never")
	fails(t, f, exitcode.Usage, "", "id", "unlink", "Google")
	fails(t, f, exitcode.NotFound, "", "id", "unlink", "GitLab", "--yes")
	assert.Zero(t, deletes(f))
	ok(t, f, "", "id", "unlink", "google", "--yes")
	assert.Equal(t, 1, deletes(f))
	stdout, _ = ok(t, f, "", "id", "unlink", "--generate-shell-completion")
	assert.Contains(t, stdout, "Google:ada@example.com")
}

func TestApps(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("GET /oauth/grants", 200, object{"list": []any{object{
		"id": first, "client": object{"name": "Assistant"}, "scopes": []string{"read", "write"}, "created_at": day,
		"calls_30d": 12, "resource": "https://team.example.com/mcp",
	}}})
	f.Answer("GET /oauth/grants/{id}/calls", 200, object{"list": []any{
		object{
			"id": second, "tool": "create_task", "outcome": "ok", "created_at": day, "duration_ms": 3,
			"target": object{"type": "task", "id": third, "label": "Write the notes"},
		},
		object{
			"id": third, "tool": "get_task", "outcome": "error", "created_at": day, "duration_ms": 3,
			"error_message": "no such task",
		},
	}})
	f.Answer("DELETE /oauth/grants/{id}", 204, nil)
	stdout, _ := ok(t, f, "", "apps", "ls")
	assert.Contains(t, stdout, "read write")
	stdout, _ = ok(t, f, "", "apps", "calls", "assistant")
	assert.Contains(t, stdout, "Write the notes")
	assert.Contains(t, stdout, "no such task")
	fails(t, f, exitcode.NotFound, "", "apps", "calls", "Other")
	fails(t, f, exitcode.Usage, "", "apps", "disconnect", "Assistant")
	assert.Zero(t, deletes(f))
	ok(t, f, "", "apps", "disconnect", "Assistant", "--yes")
	assert.Equal(t, 1, deletes(f))
	stdout, _ = ok(t, f, "", "apps", "calls", "--generate-shell-completion")
	assert.Contains(t, stdout, "Assistant:")
}

func TestSetup(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	list := object{"state": "active", "steps": []any{
		object{"key": "profile", "status": "done", "done_at": day},
		object{"key": "encryption", "status": "todo"},
		object{"key": "palette", "status": "skipped", "skipped_at": day},
		object{"key": "later_step", "status": "todo"},
	}}
	f.Answer("GET /users/me/onboarding", 200, list)
	f.Answer("PATCH /users/me/onboarding", 200, list)
	stdout, _ := ok(t, f, "", "setup")
	for _, want := range []string{"bp e2ee setup", "to do", "done", "skipped", "later_step"} {
		assert.Contains(t, stdout, want)
	}
	fails(t, f, exitcode.Usage, "", "setup", "--skip", "calls", "--reset")
	ok(t, f, "", "setup", "--skip", "calls")
	ok(t, f, "", "setup", "--unskip", "calls")
	ok(t, f, "", "setup", "--dismiss")
	ok(t, f, "", "setup", "--dismiss=false")
	ok(t, f, "", "setup", "--reset")
	var bodies []object
	for _, c := range f.Calls() {
		if c.Method == http.MethodPatch {
			bodies = append(bodies, c.Body)
		}
	}
	assert.Equal(t, []object{
		{"skip": "calls"}, {"unskip": "calls"}, {"dismiss": true}, {"dismiss": false}, {"reset": true},
	}, bodies)
	stdout, _ = ok(t, f, "", "setup", "--skip", "--generate-shell-completion")
	assert.Contains(t, stdout, "encryption:")
}

func TestExport(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /exports", 201, export(first, "pending"))
	f.Answer("GET /exports", 200, object{"list": []any{
		export(first, "pending"), export(second, "ready"), export(third, "failed"),
	}})
	f.Instance.Handle("GET /exports/{id}/content", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="../team.zip"`)
		_, _ = fmt.Fprintf(w, "zip %s", r.PathValue("id"))
	})
	_, stderr := ok(t, f, "", "export", "create")
	assert.Contains(t, stderr, first)
	stdout, _ := ok(t, f, "", "export", "ls")
	for _, want := range []string{"being built", "ready", "failed"} {
		assert.Contains(t, stdout, want)
	}

	dir := t.TempDir()
	stdout, _ = ok(t, f, "", "export", "dl", "-o", dir, "--json")
	var out object
	require.NoError(t, json.Unmarshal([]byte(stdout), &out))
	path, _ := out["path"].(string)
	assert.Equal(t, dir, filepath.Dir(path), "never out of the folder")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "zip "+second, string(data), "the latest that is ready")
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "export", "dl", "-o", dir), "--yes")
	ok(t, f, "", "export", "dl", second, "-o", dir, "--yes")
	stdout, _ = ok(t, f, "", "export", "dl", "-o", "-")
	assert.Equal(t, "zip "+second, stdout)

	assert.Contains(t, fails(t, f, exitcode.Conflict, "", "export", "dl", first), "being built")
	fails(t, f, exitcode.Failure, "", "export", "dl", third)
	fails(t, f, exitcode.NotFound, "", "export", "dl", testhelpers.UserID)
	stdout, _ = ok(t, f, "", "export", "dl", "--generate-shell-completion")
	assert.Contains(t, stdout, second)
	assert.NotContains(t, stdout, first)
}

func TestExportNone(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("POST /exports", 200, export(first, "pending"))
	f.Answer("GET /exports", 200, object{"list": []any{}})
	_, stderr := ok(t, f, "", "export", "create")
	assert.Contains(t, stderr, "still being built")
	assert.Contains(t, fails(t, f, exitcode.NotFound, "", "export", "dl"), "bp me export create")
}

func TestErase(t *testing.T) {
	t.Parallel()
	f := signedIn(t)
	f.Answer("DELETE /workspaces/members/me/data", 204, nil)
	// Neither --yes nor --confirm is enough alone.
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "erase"), "--yes")
	fails(t, f, exitcode.Usage, "", "erase", "--confirm", "team")
	assert.Contains(t, fails(t, f, exitcode.Usage, "", "erase", "--yes"), "--confirm")
	assert.Empty(t, f.Calls())
	_, stderr := ok(t, f, "", "erase", "--yes", "--confirm", "team")
	assert.Contains(t, stderr, "bp auth logout team.example.com")
	require.Len(t, f.Calls(), 1)
	assert.Equal(t, object{"confirm": "team"}, f.Calls()[0].Body)
}

func signedIn(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, me.Command)
	f.Instance.Handle("GET /workspaces/members/"+testhelpers.UserID, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(member())
	})
	return f
}

// ok runs bp me, which must work, and returns its stdout and stderr.
func ok(t *testing.T, f *testhelpers.SignedIn, stdin string, args ...string) (string, string) {
	t.Helper()
	f.Sys.Stdin = stdin
	code, stdout, stderr := f.Run(t, append([]string{"me"}, args...)...)
	require.Equal(t, exitcode.OK, code, stderr)
	return stdout, stderr
}

// fails runs bp me, which must fail with code, and returns its stderr.
func fails(t *testing.T, f *testhelpers.SignedIn, code int, stdin string, args ...string) string {
	t.Helper()
	f.Sys.Stdin = stdin
	got, _, stderr := f.Run(t, append([]string{"me"}, args...)...)
	require.Equal(t, code, got, stderr)
	return stderr
}

func deletes(f *testhelpers.SignedIn) int {
	n := 0
	for _, c := range f.Calls() {
		if c.Method == http.MethodDelete {
			n++
		}
	}
	return n
}

func member() object {
	return object{
		"user_id": testhelpers.UserID, "first_name": "Ada", "last_name": "Lovelace", "position": "Engineer",
		"is_admin": true, "since": day, "account": "active",
	}
}

func factors() object {
	return object{
		"enabled": true, "kinds": []string{"totp"}, "recovery_codes_left": 7,
		"factors": []any{object{"id": first, "kind": "totp", "name": "Phone", "created": day}},
		"trusted_browsers": []any{object{
			"id": second, "user_agent": "Firefox on Linux", "created": day, "last_used": day, "expires": day,
			"workspace": testhelpers.TeamID,
		}},
	}
}

func identities() object {
	return object{"list": []any{object{
		"id": first, "provider": "google", "name": "Google", "email": "ada@example.com", "created": day,
	}}}
}

func userSession(id, client string, current bool) object {
	return object{
		"id": id, "current": current, "created": day, "last_used_at": day, "expires_at": day,
		"client":   object{"kind": client, "name": client, "version": "1.0"},
		"location": object{"city": "Paris", "country": "FR"},
	}
}

func export(id, status string) object {
	return object{
		"id": id, "status": status, "requested_at": day, "user": testhelpers.UserID,
		"workspace": testhelpers.TeamID, "workspace_name": "Team", "size_bytes": 40,
	}
}
