package reminders_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/reminders"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
)

// tooOld makes the server of f one without the route of one reminder.
func tooOld(f *testhelpers.SignedIn) {
	f.Answer("GET /documents/reminders/{id}", http.StatusMethodNotAllowed,
		map[string]any{"type": "MethodNotAllowed", "message": "method not allowed"})
}

func lastBody(f *testhelpers.SignedIn) string {
	bodies := f.Bodies()
	return bodies[len(bodies)-1]
}

func TestAddDescription(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, reminders.Command)
	f.Answer("GET /documents/reminders/{id}", http.StatusNotFound, map[string]any{"type": "NotFound", "message": "no"})
	f.Answer("POST /documents/reminders", http.StatusCreated, item(reminder, "note", map[string]any{"note": "Call"}))
	sent := func() any {
		calls := f.Calls()
		return calls[len(calls)-1].Body["description"]
	}

	code, _, stderr := f.Run(t, "rem", "add", "tomorrow", "Call", "--description", "One\nTwo")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "One\nTwo", sent())
	f.Sys.Stdin = "From\r\nstdin\n"
	code, _, stderr = f.Run(t, "rem", "add", "tomorrow", "Call", "--description", "-")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "From\nstdin", sent())
	code, _, stderr = f.Run(t, "rem", "add", "tomorrow", strings.Repeat("é", 140))
	require.Equal(t, exitcode.OK, code, stderr, "characters, not bytes")

	posted := len(f.Calls())
	code, _, stderr = f.Run(t, "rem", "add", "tomorrow", strings.Repeat("é", 141))
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "141 characters")
	assert.Contains(t, stderr, "--description")
	for _, args := range [][]string{
		{"rem", "add", "tomorrow", "Call", "--description", strings.Repeat("a", 4001)},
		{"rem", "add", "tomorrow", "--chat", chat, "--description", "No note"},
	} {
		code, _, _ = f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code)
	}
	assert.Len(t, f.Calls(), posted, "refused before any call")

	// An older server would drop the description without a word.
	tooOld(f)
	code, _, stderr = f.Run(t, "rem", "add", "tomorrow", "Call", "--description", "More")
	assert.Equal(t, exitcode.ServerTooOld, code)
	assert.Contains(t, stderr, "too old")
	calls := f.Calls()
	assert.Equal(t, http.MethodGet, calls[len(calls)-1].Method, "nothing was set")
	code, _, stderr = f.Run(t, "rem", "add", "tomorrow", "Call")
	assert.Equal(t, exitcode.OK, code, stderr)
}

func TestEdit(t *testing.T) {
	t.Parallel()
	f := signedIn(t, mine("note", map[string]any{"note": "Call Ada", "description": "About the plan"}))
	f.Answer("PATCH "+oneOf, http.StatusOK, mine("note", map[string]any{"note": "Call Bob"}))

	for _, c := range []struct {
		args []string
		want string
	}{
		{args: []string{"--note", " Call\n Bob "}, want: `{"note":"Call Bob"}`},
		{args: []string{"--description", ""}, want: `{"description":""}`},
		{args: []string{"--tz", "UTC"}, want: `{"zone":"UTC"}`},
		{args: []string{"--when", "2031-02-03 17:30"}, want: `{"date":"2031-02-03","time":"17:30"}`},
		{args: []string{"--when", "2031-02-03"}, want: `{"date":"2031-02-03","time":""}`},
		{
			args: []string{"--when", "2031-02-03 8:00", "--tz", "Asia/Tokyo"},
			want: `{"date":"2031-02-03","time":"08:00","zone":"Asia/Tokyo"}`,
		},
	} {
		code, _, stderr := f.Run(t, append([]string{"rem", "edit", reminder}, c.args...)...)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.JSONEq(t, c.want, lastBody(f), "only what was given")
		assert.Contains(t, stderr, "Reminder changed: Call Bob")
	}

	// An offset is read in the reminder's own zone.
	f.Answer("GET "+oneOf, http.StatusOK, mine("note", map[string]any{"note": "Call", "zone": "Asia/Tokyo"}))
	code, _, stderr := f.Run(t, "rem", "update", reminder, "--when", "in 48h")
	require.Equal(t, exitcode.OK, code, stderr)
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	require.NoError(t, err)
	assert.Contains(t, lastBody(f), time.Now().In(tokyo).AddDate(0, 0, 2).Format(time.DateOnly))

	// Without a zone of its own, the local one, sent along.
	f.Answer("GET "+oneOf, http.StatusOK, mine("note", map[string]any{"note": "Call", "zone": nil}))
	code, _, stderr = f.Run(t, "rem", "edit", reminder, "--when", "2031-02-03 8:00")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.JSONEq(t, `{"date":"2031-02-03","time":"08:00","zone":"Europe/Paris"}`, lastBody(f))
}

func TestEditRefused(t *testing.T) {
	t.Parallel()
	f := signedIn(t, mine("note", map[string]any{"note": "Call Ada", "description": "More"}))
	f.Answer("PATCH "+oneOf, http.StatusConflict, map[string]any{"type": "Conflict", "message": "sent"})
	for _, args := range [][]string{
		{}, {reminder}, {reminder, "--note", ""}, {reminder, "--note", strings.Repeat("a", 141)},
		{reminder, "--when", "someday"}, {reminder, "--when", "2020-01-01"}, {reminder, "--tz", "Mars/Olympus"},
		{reminder, "--tz", ""}, {reminder, "--description", strings.Repeat("a", 4001)},
	} {
		code, _, _ := f.Run(t, append([]string{"rem", "edit"}, args...)...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
	for _, c := range f.Calls() {
		assert.NotEqual(t, http.MethodPatch, c.Method)
	}
	edit := func() (int, string) {
		code, _, stderr := f.Run(t, "rem", "edit", reminder, "--note", "New")
		return code, stderr
	}
	code, stderr := edit()
	assert.Equal(t, exitcode.Conflict, code)
	assert.Contains(t, stderr, "sent meanwhile")

	for want, r := range map[string]map[string]any{
		"follows its page":   item(reminder, "mention", map[string]any{"user": me, "document": page}),
		"I set for myself":   mine("note", map[string]any{"created_by": bob}),
		"was already sent":   mine("note", map[string]any{"sent": true}),
		"set for myself can": mine("chat", map[string]any{"user": bob}),
	} {
		f.Answer("GET "+oneOf, http.StatusOK, r)
		code, stderr = edit()
		assert.Equal(t, exitcode.Conflict, code)
		assert.Contains(t, stderr, want)
	}
	f.Answer("GET "+oneOf, http.StatusMethodNotAllowed, map[string]any{"type": "MethodNotAllowed", "message": "no"})
	code, stderr = edit()
	assert.Equal(t, exitcode.ServerTooOld, code)
	assert.Contains(t, stderr, "too old")
}

// inTerminal is bp reminders with args in interactive mode, typing keys.
func inTerminal(t *testing.T, keys []string, args ...string) app.CommandFunc {
	t.Helper()
	return func(st *app.State) *cli.Command {
		return &cli.Command{Name: "interactive", Action: func(context.Context, *cli.Command) error {
			p, err := output.New(&bytes.Buffer{}, output.Options{
				Terminal: true, Stdin: testhelpers.Keys(keys...), Locale: st.Locale,
				Getenv: func(string) string { return "" }, Size: func() (int, int, bool) { return 80, 40, true },
			})
			if err != nil {
				return err
			}
			st.Printer = p
			st.Locale.SetLocalDates(true)
			// Not the context of bp, whose global flags would set the printer again.
			return reminders.Command(st).Run(t.Context(), append([]string{"reminders"}, args...))
		}}
	}
}

func TestForms(t *testing.T) {
	t.Parallel()
	run := func(r map[string]any, keys []string, args ...string) *testhelpers.SignedIn {
		f := testhelpers.SignIn(t, inTerminal(t, keys, args...))
		f.Env["TZ"] = "Europe/Paris"
		f.Answer("GET "+oneOf, http.StatusOK, r)
		f.Answer("GET /documents/reminders/00000000-0000-0000-0000-000000000000", http.StatusNotFound,
			map[string]any{"type": "NotFound", "message": "no"})
		f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{}})
		f.Answer("PATCH "+oneOf, http.StatusOK, r)
		f.Answer("POST /documents/reminders", http.StatusCreated, r)
		code, _, stderr := f.Run(t, "interactive")
		require.Equal(t, exitcode.OK, code, stderr)
		return f
	}
	r := mine("note", map[string]any{"note": "Call Ada", "description": "One\nTwo"})

	// It starts with what the reminder is; only what is typed changes.
	f := run(r, []string{"!", "\r", "\r", "\r", "\r"}, "edit", reminder)
	assert.JSONEq(t, `{"note":"Call Ada!"}`, lastBody(f))
	f = run(r, []string{"\r", "\r", "\r", "\r"}, "edit", reminder)
	for _, c := range f.Calls() {
		assert.NotEqual(t, http.MethodPatch, c.Method, "nothing changed")
	}

	// The API takes ISO dates, whatever the form shows.
	f = run(r, []string{"\r", "\r", "\x15", "2031-02-03 17:30", "\r", "\r"}, "edit", reminder)
	assert.JSONEq(t, `{"date":"2031-02-03","time":"17:30"}`, lastBody(f))

	// A - in the form of add is a text, not stdin.
	f = run(r, []string{"tomorrow", "\r", "Call", "\r", "-", "\r", "\r"}, "add")
	calls := f.Calls()
	assert.Equal(t, "Call", calls[len(calls)-1].Body["note"])
	assert.Equal(t, "-", calls[len(calls)-1].Body["description"])
}
