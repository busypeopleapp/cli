package forms_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"busypeople.tech/server/pkg/realtime"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/commands/forms"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	formID = "0199f300-0000-7000-8000-000000000001"
	route  = "/forms/" + formID
)

type object = map[string]any

func says(text string) object { return object{"en_US": text} }

// visit is the form most tests fill in.
func visit() object {
	return object{
		"version": 1, "title": says("Book a visit"), "groups": []any{
			object{"items": []any{
				object{"type": "text", "id": "name", "label": says("Name"), "required": true},
				object{"type": "date", "id": "day", "label": says("Day"), "value": "2027-02-01"},
				object{
					"type": "text", "id": "code", "label": says("Code"), "help": says("Three letters"),
					"rules": object{"pattern": "[A-Z]{3}"}, "visible_if": object{"input": "name", "filled": true},
				},
				object{"type": "select", "id": "size", "label": says("Size"), "options": []any{
					object{"id": "s", "label": says("Small")}, object{"id": "l", "label": says("Large")},
				}},
				object{"type": "info", "text": says("See you\x1b[31m soon")},
			}},
			object{"items": []any{
				object{"type": "submit", "id": "send", "label": says("Book")},
				object{"type": "submit", "id": "sure", "label": says("Book now"), "confirm": says("Really?")},
				object{"type": "submit", "id": "person", "label": says("Sign"), "people_only": true},
				object{"type": "submit", "id": "back", "label": says("Back"), "validate": false},
			}},
		},
	}
}

func state(name string, submission int, more object) object {
	s := object{
		"id": formID, "state": name, "submission": submission, "failure": nil, "form": nil, "values": nil,
		"errors": nil, "message": nil, "open": nil, "time_zone": "Europe/Paris",
		"expires_at":  "2027-01-04T10:30:00Z",
		"integration": object{"id": "0199f300-0000-7000-8000-000000000002", "name": "Acme"},
	}
	if name == "open" {
		s["form"] = visit()
	}
	maps.Copy(s, more)
	return s
}

func signIn(t *testing.T, states ...object) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, forms.Command)
	f.Env["TZ"] = "UTC"
	f.Answer("POST /realtime/tickets", http.StatusNotImplemented, object{"type": "NoRealtime", "message": "none"})
	read := 0
	f.Answer("GET "+route, http.StatusOK, func(*http.Request) any {
		s := states[min(read, len(states)-1)]
		read++
		return s
	})
	return f
}

func values(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "values.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func posts(f *testhelpers.SignedIn) []testhelpers.Call {
	var list []testhelpers.Call
	for _, c := range f.Calls() {
		if c.Method != http.MethodGet && c.Path != "/realtime/tickets" {
			list = append(list, c)
		}
	}
	return list
}

func TestShow(t *testing.T) {
	t.Parallel()
	s := state("open", 1, object{
		"message": says("Wrong\u202e day"), "values": object{"name": "Ada", "size": "l"},
		"errors": object{"day": object{"text": says("Closed")}},
	})
	f := signIn(t, s)
	code, stdout, stderr := f.Run(t, "forms", "show", formID)
	require.Equal(t, exitcode.OK, code, stderr)
	for _, want := range []string{
		"open\n", "Acme\n", "Wrong day\n", "Book a visit\n", "Europe/Paris\n", "See you soon\n",
		"name: Name (text, required) · value: \"Ada\"\n",
		"day: Day (date) · error: Closed\n",
		"code: Code (text, depends on name) · Three letters\n",
		"size: Size (select) · one of: s = Small, l = Large · value: \"l\"\n",
		"sure: Book now (submit) · asks: Really?\n",
		"person: Sign (submit, for people only)\n",
		"back: Back (submit, sends without checking)\n",
	} {
		assert.Contains(t, stdout, want)
	}
	assert.NotContains(t, stdout, "\x1b")

	code, stdout, stderr = f.Run(t, "--json", "fm", "show", formID)
	require.Equal(t, exitcode.OK, code, stderr)
	want, err := json.Marshal(s)
	require.NoError(t, err)
	assert.JSONEq(t, string(want), stdout)
}

func TestShowDone(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("done", 2, object{
		"message": says("Booked"), "open": object{"type": "url", "url": "https://example.com/visit"},
	}))
	code, stdout, stderr := f.Run(t, "forms", "show", formID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Booked\n")
	assert.Contains(t, stdout, "https://example.com/visit\n")
}

// Nothing of a form this bp doesn't know shows, in any mode.
func TestUnknownForm(t *testing.T) {
	t.Parallel()
	later, typed := visit(), visit()
	later["version"] = 2
	typed["groups"] = append([]any{object{"items": []any{
		object{"type": "hologram", "id": "x", "label": says("X")},
	}}}, typed["groups"].([]any)...) //nolint:forcetypeassert // Written above.
	for _, form := range []object{later, typed} {
		f := signIn(t, state("open", 0, object{"form": form}))
		for _, args := range [][]string{{"forms", "show", formID}, {"--json", "forms", "show", formID}, {"forms", "submit", formID, "send"}} {
			code, stdout, stderr := f.Run(t, args...)
			assert.Equal(t, exitcode.Failure, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, "update bp")
			assert.NotContains(t, stderr, "Book")
		}
		assert.Empty(t, posts(f))
	}
}

func TestSubmit(t *testing.T) {
	t.Parallel()
	done := state("done", 3, object{"message": says("Booked")})
	f := signIn(t, state("open", 2, nil), state("waiting", 3, nil), done)
	f.Answer("POST "+route+"/submissions", http.StatusAccepted, state("waiting", 3, nil))
	code, stdout, stderr := f.Run(t, "--json", "forms", "submit", formID, "send", "--submission", "2",
		"-F", values(t, `{"name": "Ada", "code": "ABC", "size": "l"}`))
	require.Equal(t, exitcode.OK, code, stderr)
	want, err := json.Marshal(done)
	require.NoError(t, err)
	assert.JSONEq(t, string(want), stdout)
	require.Len(t, posts(f), 1)
	assert.Equal(t, object{
		"button": "send", "submission": 3.0, "values": object{"name": "Ada", "code": "ABC", "size": "l"},
	}, posts(f)[0].Body)
}

// From stdin, without waiting.
func TestSubmitNoWait(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("open", 0, nil))
	f.Sys.Stdin = `{"name": "Ada"}`
	f.Answer("POST "+route+"/submissions", http.StatusAccepted, state("waiting", 1, nil))
	code, stdout, stderr := f.Run(t, "--jq", ".state", "forms", "submit", formID, "send", "-F", "-", "--wait", "0")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"waiting\"\n", stdout)
	require.Len(t, posts(f), 1)
	reads := 0
	for _, c := range f.Calls() {
		if c.Method == http.MethodGet {
			reads++
		}
	}
	assert.Equal(t, 1, reads)
}

// The bot takes longer than --wait: the form is given as it is, sent once.
func TestSubmitStillWaiting(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("open", 0, nil), state("waiting", 1, nil))
	f.Answer("POST "+route+"/submissions", http.StatusAccepted, state("waiting", 1, nil))
	code, stdout, stderr := f.Run(t, "--jq", ".state", "forms", "submit", formID, "back", "--wait", "50ms")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"waiting\"\n", stdout)
	assert.Len(t, posts(f), 1)
}

// The realtime socket tells that the bot answered.
func TestSubmitRealtime(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("open", 0, nil))
	reads := make(chan struct{}, 10)
	n := 0
	f.Answer("GET "+route, http.StatusOK, func(*http.Request) any {
		n++
		reads <- struct{}{}
		if n < 4 { // Submit's, the first of the wait, the one once connected.
			return state([]string{"open", "waiting", "waiting"}[n-1], min(n-1, 1), nil)
		}
		return state("done", 1, nil)
	})
	f.Realtime(t, func(c *websocket.Conn) {
		for range 3 {
			<-reads
		}
		_ = c.WriteJSON(
			realtime.Frame{Type: realtime.FrameFormUpdated, Data: json.RawMessage(`{"id": "` + formID + `"}`)},
		)
		_, _, _ = c.ReadMessage()
	})
	f.Answer("POST "+route+"/submissions", http.StatusAccepted, state("waiting", 1, nil))
	start := time.Now()
	code, stdout, stderr := f.Run(t, "--jq", ".state", "forms", "submit", formID, "back")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"done\"\n", stdout)
	assert.Less(t, time.Since(start), 30*time.Second)
}

// Wrong values are told by input, never written, and not sent; a pattern
// too.
func TestSubmitBroken(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("open", 0, nil))
	file := values(t, `{"name": "Ada", "code": "secret-value", "day": "someday", "ghost": 1}`)
	code, stdout, stderr := f.Run(t, "--json", "--verbose", "forms", "submit", formID, "send", "-F", file)
	assert.Equal(t, exitcode.Failure, code)
	assert.JSONEq(t, `{"fields": {"code": ["pattern"], "day": ["format"], "ghost": ["unknown"]}}`, stdout)
	for _, want := range []string{
		"code: this is not written as expected\n", "day: expected a day", "ghost: the form has no such input\n",
	} {
		assert.Contains(t, stderr, want)
	}
	assert.NotContains(t, stderr, "secret-value")
	assert.NotContains(t, stderr, "someday")

	code, stdout, stderr = f.Run(t, "forms", "submit", formID, "send")
	assert.Equal(t, exitcode.Failure, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "name: an answer is required")
	for _, bad := range []string{"[1]", "{", `"text"`} {
		code, _, stderr = f.Run(t, "forms", "submit", formID, "send", "-F", values(t, bad))
		assert.Equal(t, exitcode.Failure, code)
		assert.Contains(t, stderr, "JSON object")
	}
	assert.Empty(t, posts(f))
}

// The server's own rules show the same way.
func TestSubmitRefused(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("open", 0, nil))
	f.Answer("POST "+route+"/submissions", http.StatusUnprocessableEntity, object{
		"type": "InvalidForm", "message": "wrong", "fields": object{"name": []string{"not_found"}},
	})
	code, stdout, stderr := f.Run(t, "--json", "forms", "submit", formID, "back")
	assert.Equal(t, exitcode.Failure, code)
	assert.JSONEq(t, `{"fields": {"name": ["not_found"]}}`, stdout)
	assert.Contains(t, stderr, "name: you can't see what is chosen")
}

func TestSubmitErrors(t *testing.T) {
	t.Parallel()
	send := []string{"forms", "submit", formID, "back"}
	for name, c := range map[string]struct {
		read   object
		args   []string
		code   int
		text   string
		posted int
	}{
		"moved on":     {state("open", 3, nil), append(send, "--submission", "2"), exitcode.Conflict, "at the submission 3", 0},
		"waiting":      {state("waiting", 1, nil), send, exitcode.Conflict, "its state is waiting", 0},
		"done":         {state("done", 1, nil), send, exitcode.Conflict, "its state is done", 0},
		"no button":    {state("open", 0, nil), []string{"forms", "submit", formID, "zap"}, exitcode.NotFound, "no button zap", 0},
		"confirm":      {state("open", 0, nil), []string{"forms", "submit", formID, "sure", "-F", "VALUES"}, exitcode.Usage, "asks: Really? Add --yes", 0},
		"confirmed":    {state("open", 0, nil), []string{"--yes", "forms", "submit", formID, "sure", "-F", "VALUES"}, exitcode.Conflict, "not now", 1},
		"people":       {state("open", 0, nil), []string{"--yes", "forms", "submit", formID, "person", "-F", "VALUES"}, exitcode.Forbidden, "for people only", 0},
		"people, json": {state("open", 0, nil), []string{"--json", "--yes", "forms", "submit", formID, "person"}, exitcode.Forbidden, "for people only", 0},
		"conflict":     {state("open", 0, nil), send, exitcode.Conflict, "not now", 1},
		"no file":      {state("open", 0, nil), append(send, "-F", "missing.json"), exitcode.Usage, "missing.json", 0},
		"bad id":       {state("open", 0, nil), []string{"forms", "submit", "x", "back"}, exitcode.Usage, "not the id of a form", 0},
		"no argument":  {state("open", 0, nil), []string{"forms", "submit", formID}, exitcode.Usage, "expected arguments", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := signIn(t, c.read)
			f.Answer(
				"POST "+route+"/submissions",
				http.StatusConflict,
				object{"type": "Conflict", "message": "not now"},
			)
			args := append([]string(nil), c.args...)
			for i := range args {
				if args[i] == "VALUES" {
					args[i] = values(t, `{"name": "Ada"}`)
				}
			}
			code, stdout, stderr := f.Run(t, args...)
			assert.Equal(t, c.code, code, stderr)
			assert.Contains(t, stderr, c.text)
			assert.Empty(t, stdout)
			assert.Len(t, posts(f), c.posted)
		})
	}
}

// The type of a 409 says why. The others have the form read again: where it
// is when it moved, else what the server says.
func TestSubmitRefusedByType(t *testing.T) {
	t.Parallel()
	const final, words = "the form can no longer be sent", "in the server's words"
	for name, c := range map[string]struct {
		kind string
		now  object
		want string
	}{
		"button over":     {"ButtonOver", nil, final + ": the button can no longer be used"},
		"form over":       {"FormOver", nil, final + ": the form is over"},
		"bot away":        {"BotUnavailable", nil, "the bot doesn't answer right now, or was removed from the channel"},
		"sent elsewhere":  {"Conflict", state("waiting", 1, nil), "at the submission 1 and its state is waiting"},
		"canceled":        {"Conflict", state("canceled", 0, nil), "its state is canceled"},
		"an older server": {"Conflict", nil, words},
		"a newer server":  {"SomethingNew", nil, words},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := signIn(t, state("open", 0, nil))
			var sent atomic.Int32
			f.Answer("GET "+route, http.StatusOK, func(*http.Request) any {
				if sent.Load() > 0 && c.now != nil {
					return c.now
				}
				return state("open", 0, nil)
			})
			f.Answer("POST "+route+"/submissions", http.StatusConflict, func(*http.Request) any {
				sent.Add(1)
				return object{"type": c.kind, "message": words}
			})
			code, stdout, stderr := f.Run(t, "forms", "submit", formID, "back")
			assert.Equal(t, exitcode.Conflict, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, c.want)
			if !strings.HasPrefix(c.want, final) {
				assert.NotContains(t, stderr, "no longer")
			}
			assert.EqualValues(t, 1, sent.Load(), "never sent again")
		})
	}
}

// Without an answer of the server, bp doesn't send again and says so.
func TestSubmitUnknown(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("open", 0, nil))
	var sent atomic.Int32
	f.Instance.Handle("POST "+route+"/submissions", func(http.ResponseWriter, *http.Request) {
		sent.Add(1)
		panic(http.ErrAbortHandler)
	})
	code, stdout, stderr := f.Run(t, "forms", "submit", formID, "back")
	assert.Equal(t, exitcode.Failure, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "may have been sent: see bp forms show "+formID)
	assert.NotContains(t, stderr, "%!")
	assert.EqualValues(t, 1, sent.Load())
}

func TestGone(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("open", 0, nil))
	gone := object{"type": "NotFound", "message": "not found"}
	f.Answer("GET "+route, http.StatusNotFound, gone)
	f.Answer("DELETE "+route, http.StatusNotFound, gone)
	for _, args := range [][]string{{"show", formID}, {"submit", formID, "back"}, {"cancel", formID}} {
		code, _, stderr := f.Run(t, append([]string{"forms"}, args...)...)
		assert.Equal(t, exitcode.NotFound, code)
		assert.Contains(t, stderr, "deleted an hour after its last change")
	}
}

func TestCancel(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("open", 0, nil))
	f.Answer("DELETE "+route, http.StatusNoContent, nil)
	code, stdout, stderr := f.Run(t, "forms", "cancel", formID)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "Form canceled")
	require.Len(t, posts(f), 1)
	assert.Equal(t, http.MethodDelete, posts(f)[0].Method)
}

func TestCompleteButtons(t *testing.T) {
	t.Parallel()
	f := signIn(t, state("open", 0, nil))
	code, stdout, _ := f.Run(t, "forms", "submit", formID, "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "send:Book\n")
	assert.Contains(t, stdout, "back:Back\n")
}
