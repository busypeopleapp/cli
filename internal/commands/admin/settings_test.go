package admin_test

import (
	"encoding/base64"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const theSecret = "s3cret?>~\nline"

// setting is a setting of the instance, fields going over what they all
// have.
func setting(key, kind, value, def string, fields object) object {
	category, _, _ := strings.Cut(key, ".")
	s := object{
		"key": key, "category": category, "type": kind, "value": value, "default": def,
		"title": "Title of " + key, "last_edited": nil, "min": nil, "max": nil,
	}
	maps.Copy(s, fields)
	return s
}

// withSettings is instance with settings of each type.
func withSettings(t *testing.T) *testhelpers.SignedIn {
	t.Helper()
	f := instance(t)
	list := []object{
		setting("sessions.duration", "duration", "2678400000000000", "2678400000000000", object{
			"min": "60000000000", "max": "31536000000000000", "description": "How long a session lasts",
		}),
		setting("auth.open", "bool", "false", "true", object{
			"public": true, "warning": "Anyone could sign up.", "last_edited": "2026-12-01T10:00:00Z",
		}),
		setting("mail.password", "string", "**************", "", object{"sensitive": true}),
		setting("mail.mode", "string", "tls", "tls", object{"values": []object{
			{"value": "tls", "label": "Encrypted"}, {"value": "plain"},
		}}),
		setting("files.size", "int64", "10", "10", object{"min": "1", "max": "100"}),
		setting("files.ratio", "float64", "0.500000", "0.500000", object{"min": "0", "max": "1"}),
		setting("files.since", "time", "1766534400000", "0", nil),
		setting("files.owner", "null_uuid", "", "", nil),
		setting("mail.from", "string", "", "", nil),
	}
	f.Answer("GET /settings", 200, func(r *http.Request) any {
		if r.URL.Query().Get("only_modified") == "true" {
			return object{"list": list[:2], "count_by_category": []object{}}
		}
		return object{"list": list, "count_by_category": []object{}}
	})
	f.Answer("GET /settings/categories", 200, object{"list": []object{{"key": "mail", "title": "Mails"}}})
	f.Answer("GET /settings/mail.nothing", 404, object{"type": "NotFound"})
	f.Answer("GET /settings/nothing", 400, object{"type": "BadRequest"})
	for _, s := range list {
		key, _ := s["key"].(string)
		f.Answer("GET /settings/"+key, 200, func(r *http.Request) any {
			if s["sensitive"] != true || r.URL.Query().Get("sensitive") != "true" {
				return s
			}
			revealed := maps.Clone(s)
			revealed["value"] = base64.RawURLEncoding.EncodeToString([]byte(theSecret))
			return revealed
		})
		if key != "mail.from" {
			f.Answer("PATCH /settings/"+key, 200, s)
		}
	}
	return f
}

// settings runs bp admin settings, which must end with code, and returns
// its stdout and its messages.
func settings(t *testing.T, f *testhelpers.SignedIn, code int, args ...string) (string, string) {
	t.Helper()
	got, stdout, stderr := f.Run(t, append([]string{"adm", "settings"}, args...)...)
	require.Equal(t, code, got, "%v: %s", args, stderr)
	return stdout, stderr
}

func TestSettings(t *testing.T) {
	t.Parallel()
	f := withSettings(t)
	stdout, _ := settings(t, f, exitcode.OK, "ls")
	assert.Contains(t, stdout, "auth.open\toff\ton\tTitle of auth.open\n")
	assert.Contains(t, stdout, "sessions.duration\t31d\t31d\t")
	assert.Contains(t, stdout, "files.ratio\t0.5\t0.5\t")
	assert.Contains(t, stdout, "files.since\t2025-12-24T00:00:00Z\t")
	assert.Contains(t, stdout, "mail.password\t(hidden)\t")
	assert.Less(t, strings.Index(stdout, "files.size"), strings.Index(stdout, "mail.mode"), "by key")
	stdout, _ = settings(t, f, exitcode.OK, "ls", "sign", "up", "--category", "auth", "--changed")
	assert.Contains(t, stdout, "auth.open")
	assert.NotContains(t, stdout, "sessions.duration", "given back its default")
	calls := f.Calls()
	assert.Equal(t, "categories=auth&search=sign%20up&only_modified=true", calls[len(calls)-1].Query)

	for key, want := range map[string]string{
		"auth.open": "off\n", "sessions.duration": "31d\n", "mail.mode": "tls\n",
	} {
		stdout, _ = settings(t, f, exitcode.OK, "get", key)
		assert.Equal(t, want, stdout)
	}
	stdout, said := settings(t, f, exitcode.Usage, "get", "mail.password")
	assert.Empty(t, stdout)
	assert.Contains(t, said, "--reveal")
	stdout, _ = settings(t, f, exitcode.OK, "get", "mail.password", "--reveal")
	assert.Equal(t, theSecret+"\n", stdout)
	stdout, _ = settings(t, f, exitcode.OK, "get", "mail.password", "--json")
	assert.NotContains(t, stdout, "s3cret")
	settings(t, f, exitcode.NotFound, "get", "nothing")
	settings(t, f, exitcode.NotFound, "get", "mail.nothing")
	settings(t, f, exitcode.Usage, "get")
}

func TestSettingSet(t *testing.T) {
	t.Parallel()
	f := withSettings(t)
	for _, c := range []struct{ key, value, want string }{
		{"sessions.duration", "1w1d12h", "734400000000000"},
		{"sessions.duration", "1h30m", "5400000000000"},
		{"files.size", "100", "100"},
		{"files.ratio", "0.25", "0.25"},
		{"files.since", "2025-12-24", "1766534400000"},
		{"files.owner", adaID, adaID},
		{"files.owner", "", ""},
		{"mail.mode", "plain", "plain"},
	} {
		settings(t, f, exitcode.OK, "set", c.key, c.value)
		got := sent(f, http.MethodPatch)
		assert.JSONEq(t, `{"value":"`+c.want+`"}`, got[len(got)-1], c.key)
	}
	_, said := settings(t, f, exitcode.OK, "set", "sessions.duration", "--default")
	assert.Contains(t, said, "sessions.duration is now 31d")
	before := len(sent(f, http.MethodPatch))
	for _, args := range [][]string{
		{"auth.open", "on"}, // Its warning.
		{"auth.open", "maybe", "--yes"},
		{"sessions.duration", "10s"},
		{"sessions.duration", "2y"},
		{"sessions.duration", "-1h"},
		{"sessions.duration", "99999999999w"},
		{"sessions.duration", ""},
		{"files.size", "101"},
		{"files.size", "0"},
		{"files.size", "ten"},
		{"files.ratio", "1.5"},
		{"files.ratio", "NaN"},
		{"files.since", "yesterday"},
		{"files.owner", "ada"},
		{"mail.mode", "ssl"},
		{"mail.password", "typed"},
		{"mail.password"},
		{"files.size"},
		{"files.size", "3", "--default"},
		{"files.size", "3", "4"},
		{"files.size", "--stdin", "--default"},
		{},
	} {
		settings(t, f, exitcode.Usage, append([]string{"set"}, args...)...)
	}
	settings(t, f, exitcode.NotFound, "set", "nothing", "1")
	assert.Len(t, sent(f, http.MethodPatch), before)

	settings(t, f, exitcode.OK, "set", "auth.open", "on", "--yes")
	f.Sys.Stdin = theSecret + "\n"
	_, said = settings(t, f, exitcode.OK, "set", "mail.password", "--stdin")
	assert.Contains(t, said, "mail.password changed")
	assert.NotContains(t, said, "s3cret")
	got := sent(f, http.MethodPatch)[before:]
	assert.JSONEq(t, `{"value":"true"}`, got[0])
	assert.JSONEq(t, `{"value":"s3cret?>~\nline"}`, got[1])
}

func TestSettingNeedsSecondFactor(t *testing.T) {
	t.Parallel()
	f := withSettings(t)
	f.Answer("PATCH /settings/mail.from", 422, object{"type": "MfaNotSetUp"})
	_, said := settings(t, f, exitcode.Failure, "set", "mail.from", "me")
	assert.Contains(t, said, "bp me mfa")
}

func TestSettingCompletion(t *testing.T) {
	t.Parallel()
	f := withSettings(t)
	for want, args := range map[string][]string{
		"sessions.duration:Title of sessions.duration": {"get"},
		"mail:Mails":        {"ls", "--category"},
		"off":               {"set", "auth.open"},
		"tls:Encrypted":     {"set", "mail.mode"},
		"31d:the value now": {"set", "sessions.duration"},
	} {
		stdout, _ := settings(t, f, exitcode.OK, append(args, "--generate-shell-completion")...)
		assert.Contains(t, stdout, want, args)
	}
	stdout, _ := settings(t, f, exitcode.OK, "set", "mail.password", "--generate-shell-completion")
	assert.NotContains(t, stdout, "***")
}
