package messages_test

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/messages"
	"busypeople.tech/cli/internal/commands/poll"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	botID         = "0199f200-0000-7000-8000-000000000001"
	integrationID = "0199f200-0000-7000-8000-000000000002"
	itemID        = "0199f200-0000-7000-8000-000000000003"
	calendarID    = "0199f200-0000-7000-8000-000000000004"
)

func button(name string, target, more map[string]any) map[string]any {
	b := map[string]any{"name": map[string]any{"en_US": name}, "target": target}
	maps.Copy(b, more)
	return b
}

func to(kind string, more ...string) map[string]any {
	target := map[string]any{"type": kind}
	for i := 0; i+1 < len(more); i += 2 {
		target[more[i]] = more[i+1]
	}
	return target
}

// local is a time as bp shows it, wherever the tests run.
func local(text string) string {
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return err.Error()
	}
	return at.Local().Format("2006-01-02 15:04")
}

// withButtons is bp on a workspace whose channel general has the message 7
// of a bot, with buttons; the user is an admin of it, or not. The
// callbacks are refused with the status refused, if any. The links the
// browser opened are returned.
func withButtons(t *testing.T, admin bool, buttons any, refused ...int) (*testhelpers.SignedIn, *[]string) {
	t.Helper()
	f := testhelpers.SignIn(t, messages.Command, poll.Command)
	f.Env["TZ"] = "UTC"
	opened := &[]string{}
	f.Sys.OpenURL = func(link string) error {
		*opened = append(*opened, link)
		return nil
	}
	serveBot(f, admin, buttons)
	if len(refused) > 0 {
		f.Answer("POST "+route+"/"+id(7)+"/actions", refused[0], map[string]any{"type": "Any", "message": "not now"})
	} else {
		f.Answer("POST "+route+"/"+id(7)+"/actions", http.StatusNoContent, nil)
	}
	f.Answer("POST /integrations/"+integrationID+"/settings", http.StatusOK,
		map[string]any{"settings_redirect": "https://acme.example.com/settings?code=C1"})
	return f, opened
}

// serveBot answers the routes of general, its message 7 and its people.
func serveBot(f *testhelpers.SignedIn, admin bool, buttons any) {
	f.Answer("GET /chats/", http.StatusOK, map[string]any{"list": []any{map[string]any{
		"id": generalID, "kind": "channel", "visibility": "public", "state": "open", "name": "general",
		"members_can_invite": true, "is_default": false, "last_seq": 7, "messages_count": 1, "members_count": 2,
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z", "membership": nil,
	}}})
	m := message(7, "Ready", map[string]any{"author": botID, "payload": map[string]any{"actions": buttons}})
	f.Answer("GET "+route, http.StatusOK, map[string]any{"list": []any{m}})
	f.Answer("GET "+route+"/"+id(7)+"/thread", http.StatusOK, map[string]any{"root": m, "replies": []any{}})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{
			"user_id":    adaID,
			"email":      "ada@example.com",
			"first_name": "Ada",
			"last_name":  "Lovelace",
			"is_admin":   admin,
		},
		map[string]any{"user_id": bobID, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
		map[string]any{
			"user_id": botID, "email": "", "first_name": "Acme", "kind": "bot",
			"bot": map[string]any{"integration": integrationID, "handle": "acme"},
		},
	}})
}

// everything is a button of each target, 11 is none bp knows.
func everything() []any {
	number := to("task")
	number["number"] = 124
	return []any{
		button("Page", to("page", "id", itemID), nil),
		button("Task", number, nil),
		button("Chat", to("chat", "id", itemID), nil),
		button("Event", to("event", "id", itemID, "calendar", calendarID), nil),
		button("Project", to("project", "id", itemID), nil),
		button("Reminders", to("reminders"), nil),
		button("Site", to("url", "url", "https://example.com/a?b=c"), nil),
		button("Settings", to("settings"), nil),
		button("Integration", to("integration"), nil),
		button("Approve", to("callback", "key", "approve"), map[string]any{"once": true, "style": "danger"}),
		button("Teleport", to("teleport"), nil),
	}
}

func TestListButtons(t *testing.T) {
	t.Parallel()
	const before = "Ready [1. Page → a page] [2. Task → the task #124] [3. Chat → a chat] [4. Event → an event] " +
		"[5. Project → a project] [6. Reminders → my reminders] [7. Site → https://example.com/a?b=c] "
	for admin, want := range map[bool]string{
		true: before + "[8. Settings → the integration's own settings] [9. Integration → the integration's page] " +
			"[10. Approve → tells the bot, works once]\n",
		false: before + "[10. Approve → tells the bot, works once]\n",
	} {
		f, opened := withButtons(t, admin, everything())
		code, stdout, stderr := f.Run(t, "msg", "ls", "general")
		require.Equal(t, exitcode.OK, code, stderr)
		assert.True(t, strings.HasSuffix(stdout, "\tAcme\t"+want), stdout)
		assert.Empty(t, *opened)
		for _, c := range f.Calls() {
			assert.Equal(t, http.MethodGet, c.Method, "listing uses no button")
		}
	}
}

func TestListButtonStates(t *testing.T) {
	t.Parallel()
	callback := to("callback", "key", "k")
	f, _ := withButtons(t, false, []any{
		button("Old", callback, map[string]any{"expires_at": "2026-01-05T10:00:00Z"}),
		button("Taken", callback, map[string]any{
			"once": true, "used": map[string]any{"by": bobID, "at": "2026-12-20T10:00:00Z"},
		}),
		button("Later", callback, map[string]any{"expires_at": "2999-01-05T10:00:00Z"}),
		button("Plain", to("url", "url", "http://example.com"), nil),
		map[string]any{"name": map[string]any{"en_US": "Open", "fr_FR": "Ouvrir"}, "target": to("reminders")},
		button("\x1b]0;owned\a\x1b[31mRed\x1b[0m\u202e\n\u009b2Jtail", to("reminders"), nil),
		button("Look-alike", to("url", "url", "https://\u0430pple.example.com/\u202e`x"), nil),
	})
	code, stdout, stderr := f.Run(t, "msg", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	for _, want := range []string{
		"[1. Old → tells the bot, expired on " + local("2026-01-05T10:00:00Z") + "]",
		"[2. Taken → tells the bot, used by Bob Martin, " + local("2026-12-20T10:00:00Z") + "]",
		"[3. Later → tells the bot, until " + local("2999-01-05T10:00:00Z") + "]",
		"[4. Plain → http://example.com, not https: bp doesn't open it]",
		"[5. Open → my reminders]",
		"[6. Red ",
		"[7. Look-alike → https://%D0%B0pple.example.com/",
	} {
		assert.Contains(t, stdout, want)
	}
	for _, never := range []string{"\x1b", "\a", "\u009b", "\u202e", "owned"} {
		assert.NotContains(t, stdout, never)
	}

	code, stdout, stderr = f.Run(t, "--lang", "fr_FR", "msg", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "[5. Ouvrir → ")
}

// disabled is a button that only shows its name.
func disabled(name string, more map[string]any) map[string]any {
	b := map[string]any{"name": map[string]any{"en_US": name}, "disabled": true}
	maps.Copy(b, more)
	return b
}

// A disabled button shows its name to everyone and keeps its number; it
// can't be used, and nothing is sent.
func TestDisabledButton(t *testing.T) {
	t.Parallel()
	thanks := disabled("Form filled, thanks", map[string]any{"style": "info"})
	thanks["name"] = map[string]any{"en_US": "Form filled, thanks", "fr_FR": "Formulaire rempli, merci"}
	f, opened := withButtons(t, false, []any{
		button("Go", to("callback", "key", "go"), nil),
		thanks,
		map[string]any{"name": map[string]any{"en_US": "Neither"}},
		button("No", nil, map[string]any{"disabled": false}),
		button("Site", to("url", "url", "https://example.com/a"), nil),
	})
	code, stdout, stderr := f.Run(t, "msg", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.True(t, strings.HasSuffix(stdout, "\tReady [1. Go → tells the bot] "+
		"[2. Form filled, thanks (disabled)] [5. Site → https://example.com/a]\n"), stdout)
	code, stdout, stderr = f.Run(t, "--lang", "fr_FR", "msg", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "[2. Formulaire rempli, merci (désactivé)]")

	code, stdout, stderr = f.Run(t, "--jq", ".[0].payload.actions[1]", "msg", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	want, err := json.Marshal(thanks)
	require.NoError(t, err)
	assert.JSONEq(t, string(want), stdout)

	code, stdout, _ = f.Run(t, "msg", "act", "general", "7", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.NotContains(t, stdout, "2:")

	for number, want := range map[string]string{
		"2": "the button 2 is disabled",
		"3": "doesn't know what the button 3 does",
	} {
		code, stdout, stderr = f.Run(t, "msg", "act", "general", "7", number)
		assert.Contains(t, stderr, want)
		assert.Empty(t, stdout)
		assert.Equal(t, map[string]int{"2": exitcode.Conflict, "3": exitcode.Failure}[number], code)
	}
	for _, c := range f.Calls() {
		assert.Equal(t, http.MethodGet, c.Method, "nothing is sent")
	}
	code, stdout, stderr = f.Run(t, "msg", "act", "general", "7", "5")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "https://example.com/a\n", stdout)
	assert.Empty(t, *opened)
}

// What is wrong is left out, and the numbers of the others stay.
func TestMalformedButtons(t *testing.T) {
	t.Parallel()
	f, _ := withButtons(t, true, []any{
		"text", nil, map[string]any{"name": "Name", "target": "page"},
		button("", to("reminders"), nil),
		button("No id", to("page"), nil),
		button("Bad id", to("page", "id", "../../x"), nil),
		button("No number", to("task", "id", itemID), nil),
		button("No calendar", to("event", "id", itemID), nil),
		button("No key", to("callback"), nil),
		button("Bad limit", to("reminders"), map[string]any{"expires_at": "soon"}),
		map[string]any{"name": map[string]any{"de_DE": "Nur Deutsch"}, "target": to("reminders")},
		button("Good", to("reminders"), nil),
	})
	code, stdout, stderr := f.Run(t, "msg", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.True(t, strings.HasSuffix(stdout, "\tReady [12. Good → my reminders]\n"), stdout)

	for _, odd := range []any{"text", 3, map[string]any{"a": 1}, nil} {
		f, _ = withButtons(t, true, odd)
		code, stdout, stderr = f.Run(t, "msg", "ls", "general")
		require.Equal(t, exitcode.OK, code, stderr)
		assert.True(t, strings.HasSuffix(stdout, "\tReady\n"), stdout)
	}
}

// The JSON modes give the buttons as the server does.
func TestButtonsJSON(t *testing.T) {
	t.Parallel()
	buttons := append(everything(), map[string]any{"odd": true})
	want, err := json.Marshal(buttons)
	require.NoError(t, err)
	f, _ := withButtons(t, false, buttons)
	for mode, path := range map[string]string{"--json": ".[0].payload.actions", "--jsonl": ""} {
		args := []string{mode, "msg", "ls", "general"}
		if path != "" {
			args = []string{"--jq", path, "msg", "ls", "general"}
		}
		code, stdout, stderr := f.Run(t, args...)
		require.Equal(t, exitcode.OK, code, stderr)
		if path != "" {
			assert.JSONEq(t, string(want), stdout)
			continue
		}
		var m struct {
			Payload struct {
				Actions json.RawMessage `json:"actions"`
			} `json:"payload"`
		}
		require.NoError(t, json.Unmarshal([]byte(stdout), &m))
		assert.JSONEq(t, string(want), string(m.Payload.Actions))
	}
}

func TestAct(t *testing.T) {
	t.Parallel()
	f, opened := withButtons(t, true, everything())
	const base = "http://team.example.com"
	for number, link := range map[string]string{
		"1": base + "/docs/" + itemID + "/open",
		"2": base + "/tasks/124",
		"3": base + "/chats/" + itemID,
		"4": base + "/calendar?event=" + itemID + "&event_calendar=" + calendarID,
		"5": base + "/projects/" + itemID,
		"6": base + "/reminders",
		"7": "https://example.com/a?b=c",
		"8": "https://acme.example.com/settings?code=C1",
		"9": base + "/workspace/integrations/" + integrationID,
	} {
		*opened = nil
		code, stdout, stderr := f.Run(t, "msg", "act", "general", "7", number)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Equal(t, link+"\n", stdout)
		assert.Empty(t, *opened, "no browser unasked")

		code, stdout, stderr = f.Run(t, "msg", "act", "general", id(7), number, "--web")
		require.Equal(t, exitcode.OK, code, stderr)
		assert.Empty(t, stdout)
		assert.Equal(t, []string{link}, *opened)
		assert.NotContains(t, stderr, "code=C1", "it signs in")
	}
	*opened = nil
	code, stdout, stderr := f.Run(t, "--jq", ".url", "msg", "act", "general", "7", "7")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"https://example.com/a?b=c\"\n", stdout)
	assert.Empty(t, *opened)

	code, stdout, stderr = f.Run(t, "msg", "act", "general", "7", "10")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "button 10 of the message 7 used: Approve")
	calls := f.Calls()
	last := calls[len(calls)-1]
	assert.Equal(t, http.MethodPost, last.Method)
	assert.Equal(t, route+"/"+id(7)+"/actions", last.Path)
	assert.Equal(t, map[string]any{"key": "approve"}, last.Body)
}

// On a terminal, act asks where to open what bp can show, and only that.
func TestActAsks(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		button, keys string
		flags        []string
		code         int
		shown, link  string
	}{
		"in bp":        {button: "1", keys: "o", shown: "docs show " + itemID},
		"a task":       {button: "2", keys: "o", shown: "tasks show 124"},
		"a chat":       {button: "3", keys: "o", shown: "chat " + itemID},
		"an event":     {button: "4", keys: "o", shown: "events show " + itemID},
		"a project":    {button: "5", keys: "o", shown: "projects show " + itemID},
		"reminders":    {button: "6", keys: "o", shown: "reminders"},
		"integration":  {button: "9", keys: "o", shown: "integrations show " + integrationID},
		"on the web":   {button: "1", keys: "w", link: "/docs/" + itemID + "/open"},
		"nowhere":      {button: "1", keys: "\x1b", code: exitcode.Failure},
		"--web":        {button: "1", flags: []string{"--web"}, link: "/docs/" + itemID + "/open"},
		"--no-browser": {button: "1", flags: []string{"--no-browser"}},
		"a site":       {button: "7", link: "https://example.com/a?b=c"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			shown := ""
			var commands []app.CommandFunc
			for _, name := range []string{"docs", "tasks", "chat", "events", "projects", "reminders", "integrations"} {
				commands = append(commands, func(*app.State) *cli.Command {
					return &cli.Command{Name: name, Action: func(_ context.Context, cmd *cli.Command) error {
						shown = strings.Join(append([]string{name}, cmd.Args().Slice()...), " ")
						return nil
					}}
				})
			}
			f, opened := withButtons(t, true, everything())
			code, _, stderr := testhelpers.RunSystem(t, f.Sys, f.Env, append(commands, onTerminal(t, c.keys)),
				append([]string{"msg", "act", "general", "7", c.button}, c.flags...)...)
			assert.Equal(t, c.code, code, stderr)
			assert.Equal(t, c.shown, shown)
			if c.link == "" {
				assert.Empty(t, *opened)
				return
			}
			require.Len(t, *opened, 1)
			assert.Contains(t, (*opened)[0], c.link)
		})
	}
}

// onTerminal is bp messages on a terminal, where keys are typed.
func onTerminal(t *testing.T, keys string) app.CommandFunc {
	t.Helper()
	return func(st *app.State) *cli.Command {
		cmd := messages.Command(st)
		cmd.Before = func(ctx context.Context, _ *cli.Command) (context.Context, error) {
			var err error
			st.Printer, err = output.New(io.Discard, output.Options{
				Terminal: true, Stdin: testhelpers.Keys(keys), Locale: st.Locale,
				Size: func() (int, int, bool) { return 80, 24, true },
			})
			return ctx, err
		}
		return cmd
	}
}

// A form is opened, waited for and printed, without asking anything: it is
// no button to tell the bot with.
func TestActForm(t *testing.T) {
	t.Parallel()
	form := to("form", "key", "visit")
	f, _ := withButtons(t, false, []any{
		button("Book", form, nil),
		button("Taken", form, map[string]any{"once": true, "used": map[string]any{
			"by": bobID, "at": "2026-12-20T10:00:00Z",
		}}),
	})
	state := func(name string) map[string]any {
		return map[string]any{
			"id": itemID, "state": name, "submission": 0, "time_zone": "UTC", "expires_at": "2027-01-04T10:30:00Z",
			"integration": map[string]any{"id": integrationID, "name": "Acme"},
		}
	}
	f.Answer("POST "+route+"/"+id(7)+"/forms", http.StatusCreated, state("waiting"))
	f.Answer("GET /forms/"+itemID, http.StatusOK, state("done"))
	f.Answer(
		"POST /realtime/tickets",
		http.StatusNotImplemented,
		map[string]any{"type": "NoRealtime", "message": "none"},
	)
	code, stdout, stderr := f.Run(t, "msg", "ls", "general")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "[1. Book → a form to fill in] [2. Taken → a form to fill in, used by Bob Martin")

	code, stdout, stderr = f.Run(t, "--jq", ".state", "msg", "act", "general", "7", "1")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "\"done\"\n", stdout)
	code, stdout, stderr = f.Run(t, "msg", "act", "general", "7", "1", "--wait", "0")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Form: "+itemID+"\nState: waiting\nBot: Acme\n")
	for _, c := range f.Calls() {
		if strings.HasSuffix(c.Path, "/forms") {
			assert.Equal(t, map[string]any{"key": "visit"}, c.Body)
		}
	}
	code, _, stderr = f.Run(t, "msg", "act", "general", "7", "2")
	assert.Equal(t, exitcode.Conflict, code)
	assert.Contains(t, stderr, "already used")
}

func TestActRefused(t *testing.T) {
	t.Parallel()
	callback := to("callback", "key", "k")
	f, opened := withButtons(t, false, []any{
		button("Old", callback, map[string]any{"expires_at": "2026-01-05T10:00:00Z"}),
		button("Taken", callback, map[string]any{"used": map[string]any{"by": bobID, "at": "2026-12-20T10:00:00Z"}}),
		button("Plain", to("url", "url", "http://example.com"), nil),
		button("Script", to("url", "url", "javascript:alert(1)"), nil),
		button("Disguised", to("url", "url", "https://example.com@evil.example.net/"), nil),
		button("Settings", to("settings"), nil),
		button("Integration", to("integration"), nil),
		button("Teleport", to("teleport"), nil),
	})
	for number, want := range map[string]struct {
		code int
		text string
	}{
		"1": {exitcode.Conflict, "expired on " + local("2026-01-05T10:00:00Z")},
		"2": {exitcode.Conflict, "already used"},
		"3": {exitcode.Failure, "not https"},
		"4": {exitcode.Failure, "bp doesn't open it"},
		"5": {exitcode.Failure, "bp doesn't open it"},
		"6": {exitcode.Forbidden, "for the admins"},
		"7": {exitcode.Forbidden, "for the admins"},
		"8": {exitcode.Failure, "doesn't know what the button 8 does"},
		"9": {exitcode.NotFound, "no button 9"},
		"0": {exitcode.NotFound, "no button 0"},
		"x": {exitcode.Usage, "not the number of a button"},
	} {
		code, stdout, stderr := f.Run(t, "msg", "act", "general", "7", number, "--web")
		assert.Equal(t, want.code, code, number)
		assert.Contains(t, stderr, want.text, number)
		assert.Empty(t, stdout, number)
	}
	assert.Empty(t, *opened)
	for _, c := range f.Calls() {
		assert.Equal(t, http.MethodGet, c.Method)
	}
	code, _, _ := f.Run(t, "msg", "act", "general", "7")
	assert.Equal(t, exitcode.Usage, code)
}

// The server has the last word on a callback.
func TestActAnswers(t *testing.T) {
	t.Parallel()
	for status, want := range map[int]int{
		http.StatusConflict: exitcode.Conflict, http.StatusNotFound: exitcode.NotFound,
	} {
		f, _ := withButtons(t, false, []any{button("Go", to("callback", "key", "k"), nil)}, status)
		code, _, stderr := f.Run(t, "msg", "act", "general", "7", "1")
		assert.Equal(t, want, code)
		assert.Contains(t, stderr, "not now")
	}
}

// The type of a 409 says why, not its text; an older server only says
// Conflict.
func TestActRefusedByType(t *testing.T) {
	t.Parallel()
	for kind, want := range map[string]string{
		"ButtonOver":     "the button can no longer be used",
		"FormOver":       "the form is over",
		"BotUnavailable": "the bot doesn't answer right now, or was removed from the channel",
		"Conflict":       "in the server's words",
		"SomethingNew":   "in the server's words",
	} {
		for _, target := range []string{"callback", "form"} {
			t.Run(kind+" "+target, func(t *testing.T) {
				t.Parallel()
				f, _ := withButtons(t, false, []any{button("Go", to(target, "key", "k"), nil)})
				refusal := map[string]any{"type": kind, "message": "in the server's words"}
				f.Answer("POST "+route+"/"+id(7)+"/actions", http.StatusConflict, refusal)
				f.Answer("POST "+route+"/"+id(7)+"/forms", http.StatusConflict, refusal)
				code, stdout, stderr := f.Run(t, "msg", "act", "general", "7", "1")
				assert.Equal(t, exitcode.Conflict, code)
				assert.Empty(t, stdout)
				assert.Contains(t, stderr, want)
				if kind != "ButtonOver" {
					assert.NotContains(t, stderr, "no longer")
				}
			})
		}
	}
}

func TestCompleteButtons(t *testing.T) {
	t.Parallel()
	buttons := append(
		everything(),
		button("Old", to("reminders"), map[string]any{"expires_at": "2026-01-05T10:00:00Z"}),
	)
	f, _ := withButtons(t, false, buttons)
	code, stdout, _ := f.Run(t, "msg", "act", "general", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "7:Acme")
	code, stdout, _ = f.Run(t, "msg", "act", "general", "7", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "1:Page → a page\n")
	assert.Contains(t, stdout, "10:Approve → tells the bot\n")
	for _, not := range []string{"Settings", "Teleport", "Old"} {
		assert.NotContains(t, stdout, not)
	}
}

// --follow shows a message again once one of its buttons is used.
func TestFollowButtons(t *testing.T) {
	t.Parallel()
	f, _ := withButtons(t, false, nil)
	event := func(n int, buttons ...any) map[string]any {
		return map[string]any{"seq": n, "type": "message.updated", "data": message(7, "Ready", map[string]any{
			"author": botID, "payload": map[string]any{"actions": buttons},
		})}
	}
	f.Answer("POST /realtime/tickets", http.StatusNotImplemented, map[string]any{"type": "None", "message": "none"})
	f.Instance.Handle("GET /chats/"+generalID+"/events", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("after") != "7" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"type": "Forbidden", "message": "not a member"}`))
			return
		}
		answer(w, map[string]any{"more": true, "list": []any{
			event(8, button("Quiet", to("callback", "key", "k"), nil)),
			event(9, button("Go", to("callback", "key", "k"), map[string]any{
				"once": true, "used": map[string]any{"by": bobID, "at": "2026-12-20T10:00:00Z"},
			})),
		}})
	})
	code, stdout, _ := f.Run(t, "msg", "ls", "general", "--follow")
	assert.Equal(t, exitcode.Forbidden, code)
	assert.Contains(t, stdout, "[1. Go → tells the bot, used by Bob Martin, "+local("2026-12-20T10:00:00Z")+"]")
	assert.NotContains(t, stdout, "Quiet")
}

// Writing to a bot that only sends is the server's to refuse, without a
// request more.
func TestOnlySends(t *testing.T) {
	t.Parallel()
	f, _ := withButtons(t, false, nil)
	refusal := map[string]any{"type": "Conflict", "message": "this bot only sends messages: you cannot write to it"}
	f.Answer("POST "+route, http.StatusConflict, refusal)
	f.Answer("PATCH "+route+"/"+id(7), http.StatusConflict, refusal)
	f.Answer("POST /files", http.StatusConflict, refusal)
	f.Answer("GET "+route+"/"+id(7)+"/edits", http.StatusOK,
		map[string]any{"message": message(7, "Ready", nil), "edits": []any{}})
	for _, args := range [][]string{
		{"msg", "send", "general", "Hi"},
		{"msg", "edit", "general", "7", "Hi"},
		{"msg", "send", "general", "-a", "button_test.go"},
		{"poll", "create", "general", "Lunch?", "-o", "Yes", "-o", "No"},
	} {
		code, _, stderr := f.Run(t, args...)
		assert.Equal(t, exitcode.Conflict, code, args)
		assert.Contains(t, stderr, "this bot only sends messages: you cannot write to it", args)
	}
}
