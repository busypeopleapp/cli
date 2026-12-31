package formview_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/forms"
	"busypeople.tech/cli/internal/commands/messages"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	chatID    = "0199f400-0000-7000-8000-000000000001"
	messageID = "0199f400-0000-7000-8000-000000000002"
	botID     = "0199f400-0000-7000-8000-000000000003"
	formID    = "0199f400-0000-7000-8000-000000000004"
	openChat  = "0199f400-0000-7000-8000-000000000009"
	sealed    = "0199f400-0000-7000-8000-00000000000a"

	enter = "\r"
	esc   = "\x1b"
	down  = "\x1b[B"
)

type (
	object = map[string]any
	list   = []any
	step   = [2]string
)

func says(text string) object { return object{"en_US": text} }

func with(base, more object) object {
	out := object{}
	maps.Copy(out, base)
	maps.Copy(out, more)
	return out
}

func input(kind, id, label string, more object) object {
	return with(object{"type": kind, "id": id, "label": says(label)}, more)
}

// form is a form of items, with the buttons after them.
func form(title string, items list, buttons ...any) object {
	groups := list{}
	if len(items) > 0 {
		groups = append(groups, object{"items": items})
	}
	return object{"version": 1, "title": says(title), "groups": append(groups, object{"items": buttons})}
}

func send(more object) object { return input("submit", "send", "Send it", more) }

func state(name string, submission int, more object) object {
	return with(object{
		"id": formID, "state": name, "submission": submission, "failure": nil, "form": nil, "values": nil,
		"errors": nil, "message": nil, "open": nil, "time_zone": "UTC", "expires_at": "2027-01-04T10:30:00Z",
		"integration": object{"id": botID, "name": "Acme"},
	}, more)
}

// bot is an instance whose bot has a form, and the terminal bp runs on.
type bot struct {
	*testhelpers.SignedIn

	dialog *testhelpers.Dialog
	mu     sync.Mutex
	now    object
	posted []object
	opened []string
	shown  []string
	// answer gives the state after a submission, and actions the buttons of
	// the message.
	answer  func(n int, body object) (int, object)
	actions list
}

// newBot is bp on a terminal, on an instance whose form is first, then what
// answer gives to each submission: the state of the form, once read, and
// the status of the submission.
func newBot(t *testing.T, first object, answer func(n int, body object) (int, object)) *bot {
	t.Helper()
	b := &bot{dialog: testhelpers.NewDialog(t), now: first, answer: answer}
	b.actions = list{object{"name": says("Book"), "target": object{"type": "form", "key": "visit"}}}
	b.SignedIn = testhelpers.SignIn(t, b.command(messages.Command), b.command(forms.Command), b.docs)
	b.Env["TZ"] = "UTC"
	b.Sys.OpenURL = func(link string) error {
		b.opened = append(b.opened, link)
		return nil
	}
	b.Answer("GET /chats/{chat}/messages/{message}/thread", http.StatusOK, func(*http.Request) any {
		b.mu.Lock()
		defer b.mu.Unlock()
		return object{"replies": list{}, "root": object{
			"id": messageID, "chat": chatID, "seq": 7, "kind": "message", "author": botID, "text": "Book",
			"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z", "replies_count": 0,
			"payload": object{"actions": b.actions},
		}}
	})
	b.Answer("GET /chats/"+chatID, http.StatusOK, chat(chatID, "general", "public"))
	b.Answer("GET /workspaces/members_batch", http.StatusOK, object{"list": list{}})
	b.Answer("POST /realtime/tickets", http.StatusNotImplemented, object{"type": "NoRealtime", "message": "none"})
	read := func(*http.Request) any {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.now
	}
	b.Answer("POST /chats/{chat}/messages/{message}/forms", http.StatusOK, read)
	b.Answer("GET /forms/"+formID, http.StatusOK, read)
	b.Instance.Handle("POST /forms/"+formID+"/submissions", func(w http.ResponseWriter, r *http.Request) {
		var body object
		_ = json.NewDecoder(r.Body).Decode(&body)
		b.mu.Lock()
		defer b.mu.Unlock()
		b.posted = append(b.posted, body)
		status, next := b.answer(len(b.posted), body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status != http.StatusAccepted {
			_ = json.NewEncoder(w).Encode(next)
			return
		}
		b.now = next
		_ = json.NewEncoder(w).Encode(state("waiting", len(b.posted), nil))
	})
	return b
}

func chat(id, name, visibility string) object {
	return object{
		"id": id, "kind": "channel", "visibility": visibility, "state": "open", "name": name,
		"members_can_invite": true, "is_default": false, "last_seq": 7, "messages_count": 1, "members_count": 2,
		"created_at": "2026-12-01T10:00:00Z", "updated_at": "2026-12-01T10:00:00Z", "membership": nil,
	}
}

// command is a command of bp on the terminal of b.
func (b *bot) command(of app.CommandFunc) app.CommandFunc {
	return func(st *app.State) *cli.Command {
		cmd := of(st)
		cmd.Before = func(ctx context.Context, _ *cli.Command) (context.Context, error) {
			var err error
			st.Printer, err = output.New(b.dialog.Out, output.Options{
				Terminal: true, Stdin: b.dialog.In, Locale: st.Locale, Stderr: b.dialog.Out,
				Size: func() (int, int, bool) { return 100, 40, true },
			})
			return ctx, err
		}
		return cmd
	}
}

// docs is bp docs, which only tells what it is asked to show.
func (b *bot) docs(*app.State) *cli.Command {
	return &cli.Command{Name: "docs", Action: func(_ context.Context, cmd *cli.Command) error {
		b.shown = append(b.shown, cmd.Args().Slice()...)
		return nil
	}}
}

// act runs bp messages act, answered by steps, and gives its exit code and
// stderr.
func (b *bot) act(t *testing.T, steps []step, flags ...string) (int, string) {
	t.Helper()
	return b.run(t, steps, append(flags, "messages", "act", chatID, messageID, "1")...)
}

func (b *bot) run(t *testing.T, steps []step, args ...string) (int, string) {
	t.Helper()
	played := b.dialog.Play(t, steps...)
	code, _, stderr := testhelpers.RunSystem(t, b.Sys, b.Env,
		[]app.CommandFunc{b.command(messages.Command), b.command(forms.Command), b.docs}, args...)
	played()
	return code, stderr
}

// ends is a bot that is done after one submission.
func ends(more object) func(int, object) (int, object) {
	return func(n int, _ object) (int, object) {
		return http.StatusAccepted, state("done", n, with(object{"message": says("Booked")}, more))
	}
}

func values(t *testing.T, posted object) object {
	t.Helper()
	v, ok := posted["values"].(object)
	require.True(t, ok)
	return v
}

// Two steps, with a condition, an error of the bot, and a page at the end.
func TestSteps(t *testing.T) {
	t.Parallel()
	first := form("Visit", list{
		object{"type": "info", "callout": "warning", "text": says(
			"See [the rules](https://example.com/rules) &#27;[31m")},
		input("text", "name", "Name", object{"required": true, "help": says("As on your card")}),
		input("text", "ref", "Reference", object{"readonly": true, "value": "R-1"}),
		input("switch", "guest", "With a guest", nil),
		input("text", "who", "Who", object{"visible_if": object{"input": "guest", "equals": true}}),
		input("number", "count", "Count", object{"rules": object{"min": 1}}),
	}, send(object{"waiting": says("Looking for days")}))
	second := form("Pick a day", list{input("date", "day", "Day", object{"value": "2027-02-01"})}, send(nil))
	b := newBot(t, state("open", 0, object{"form": first}), func(n int, _ object) (int, object) {
		switch n {
		case 1:
			return http.StatusAccepted, state("open", 1, object{"form": second})
		case 2:
			return http.StatusAccepted, state("open", 2, object{
				"form": second, "values": object{"day": "2027-02-01"}, "message": says("Not that day"),
				"errors": object{"day": object{"text": says("We are closed")}},
			})
		}
		return ends(object{"open": object{"type": "page", "id": formID}})(n, nil)
	})
	code, stderr := b.act(t, []step{
		{"https://example.com/rules", ""},
		{"As on your card", enter},
		{"an answer is required", "Ada" + enter},
		{"Name: Ada", ""},
		{"Reference: R-1", ""},
		{"With a guest", "n"},
		{"With a guest: No", ""},
		{"Count (optional)", "0" + enter},
		{"1 or more", "\x7f2" + enter},
		{"Count: 2", ""},
		{"What next?", enter},
		{"Pick a day", ""},
		{"2027-02-01", enter},
		{"What next?", enter},
		{"Not that day", ""},
		{"Day: We are closed", ""},
		{"2027-02-01", "\x152027-02-02" + enter},
		{"Day: 2027-02-02", ""},
		{"What next?", enter},
		{"Booked", ""},
		{"open in bp", "o"},
	})
	require.Equal(t, exitcode.OK, code, stderr)
	require.Len(t, b.posted, 3)
	assert.Equal(t, object{
		"button": "send", "submission": 1.0, "values": object{"name": "Ada", "guest": false, "count": 2.0},
	}, b.posted[0])
	assert.Equal(t, object{"button": "send", "submission": 2.0, "values": object{"day": "2027-02-01"}}, b.posted[1])
	assert.Equal(t, object{"button": "send", "submission": 3.0, "values": object{"day": "2027-02-02"}}, b.posted[2])
	assert.Equal(t, []string{"show", formID}, b.shown)
	assert.NotContains(t, b.dialog.Text(), "\x1b")
	assert.Contains(t, b.dialog.Text(), "&#27;", "not the character it names")
}

// The bot takes too long: the answers are kept, and only the person sends
// them again.
func TestTimeout(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{input("text", "name", "Name", nil)}, send(nil))
	b := newBot(t, state("open", 0, object{"form": f}), func(n int, body object) (int, object) {
		if n == 1 {
			return http.StatusAccepted, state("open", 1, object{
				"form": f, "failure": "timeout", "values": body["values"],
			})
		}
		return ends(nil)(n, nil)
	})
	code, stderr := b.act(t, []step{
		{"Name (optional)", "Ada" + enter},
		{"What next?", enter},
		{"Your answers are kept", ""},
		{"What next?", enter},
		{"Booked", ""},
	})
	require.Equal(t, exitcode.OK, code, stderr)
	require.Len(t, b.posted, 2)
	assert.Equal(t, object{"name": "Ada"}, values(t, b.posted[1]))
	assert.InDelta(t, 2, b.posted[1]["submission"], 0)
}

// bp's own wait is over before the bot answers: it asks whether to go on.
func TestKeepWaiting(t *testing.T) {
	t.Parallel()
	b := newBot(t, state("waiting", 0, nil), ends(nil))
	code, stderr := b.run(t, []step{{"Keep waiting?", "n"}},
		"messages", "act", chatID, messageID, "1", "--wait", "1ms")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "it stays open")
	assert.NotContains(t, stderr, "lost")
}

// Leaving keeps the form, says what is lost, and sends or cancels nothing.
func TestLeave(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{input("text", "name", "Name", nil), input("text", "city", "City", nil)}, send(nil))
	for name, c := range map[string]struct {
		steps []step
		lost  bool
	}{
		"at once":     {steps: []step{{"Name (optional)", esc}}},
		"after one":   {steps: []step{{"Name (optional)", "Ada" + enter}, {"City (optional)", "\x03"}}, lost: true},
		"at the menu": {steps: []step{{"Name (optional)", enter}, {"City (optional)", enter}, {"What next?", down + down + down + enter}}, lost: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newBot(t, state("open", 0, object{"form": f}), ends(nil))
			code, stderr := b.act(t, c.steps)
			assert.Equal(t, exitcode.Failure, code)
			assert.Contains(t, stderr, "it stays open")
			assert.Equal(t, c.lost, strings.Contains(stderr, "are lost"), stderr)
			assert.Empty(t, b.posted)
			for _, call := range b.Calls() {
				assert.NotEqual(t, http.MethodDelete, call.Method)
			}
		})
	}
}

// Cancel is its own choice.
func TestCancel(t *testing.T) {
	t.Parallel()
	f := form("Visit", nil, send(nil))
	b := newBot(t, state("open", 0, object{"form": f}), ends(nil))
	b.Instance.Handle("DELETE /forms/"+formID, func(w http.ResponseWriter, _ *http.Request) {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.now = state("canceled", 0, nil)
		w.WriteHeader(http.StatusNoContent)
	})
	code, stderr := b.act(t, []step{{"What next?", down + enter}, {"Form canceled", ""}})
	assert.Equal(t, exitcode.OK, code, stderr)
	assert.Empty(t, b.posted)
}

// Changing an answer may show another question; the values of the rules
// broken are asked again.
func TestChange(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{
		input("select", "kind", "Kind", object{"options": list{
			object{
				"id":    "a",
				"label": says("Alpha"),
			},
			object{"id": "b", "label": says("Beta"), "description": says("The second")},
		}}),
		input("text", "why", "Why", object{"required": true, "visible_if": object{"input": "kind", "equals": "b"}}),
	}, send(nil), input("submit", "back", "Back", object{"validate": false}))
	b := newBot(t, state("open", 0, object{"form": f}), ends(nil))
	code, stderr := b.act(t, []step{
		{"Kind (optional)", down + enter},
		{"Kind: Alpha", ""},
		{"What next?", down + down + enter},
		{"Which answer?", enter},
		{"Beta · The second", down + enter},
		{"Kind: Beta", ""},
		{"Why", enter}, // Taken empty: Back asks for nothing.
		{"What next?", enter},
		{"Why: an answer is required", ""},
		{"Why", "Because" + enter},
		{"What next?", enter},
		{"Booked", ""},
	})
	require.Equal(t, exitcode.OK, code, stderr)
	require.Len(t, b.posted, 1)
	assert.Equal(t, object{"kind": "b", "why": "Because"}, values(t, b.posted[0]))
}

// What is refused by the server only is asked again.
func TestRefused(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{input("text", "name", "Name", nil)}, send(nil))
	b := newBot(t, state("open", 0, object{"form": f}), func(n int, _ object) (int, object) {
		if n == 1 {
			return http.StatusUnprocessableEntity, object{
				"type": "InvalidForm", "message": "wrong", "fields": object{"name": list{"bot_access"}},
			}
		}
		return ends(nil)(n, nil)
	})
	code, stderr := b.act(t, []step{
		{"Name (optional)", "Ada" + enter},
		{"What next?", enter},
		{"Name: the bot can't see what is chosen", ""},
		{"Name (optional)", "Bob" + enter},
		{"What next?", enter},
		{"Booked", ""},
	})
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, object{"name": "AdaBob"}, values(t, b.posted[1]))
}

// Sent from elsewhere meanwhile, the form is read again.
func TestConflict(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{input("text", "name", "Name", nil)}, send(nil))
	var b *bot
	b = newBot(t, state("open", 0, object{"form": f}), func(int, object) (int, object) {
		b.now = state("done", 1, object{"message": says("Done elsewhere")})
		return http.StatusConflict, object{"type": "Conflict", "message": "read it again"}
	})
	code, stderr := b.act(t, []step{
		{"Name (optional)", enter}, {"What next?", enter}, {"already sent", ""}, {"Done elsewhere", ""},
	})
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Len(t, b.posted, 1)
}

// Someone else's answer had the bot replace its button: the form can't be
// sent, and what was typed is shown whole.
func TestButtonGone(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{
		input("text", "name", "Name", nil),
		input("text", "city", "City", nil),
		input("multiline", "note", "Note", object{"value": "First line\nSecond"}),
		input("member", "who", "Who", nil),
	}, send(nil))
	b := newBot(t, state("open", 0, object{"form": f}), func(int, object) (int, object) {
		return http.StatusConflict, object{"type": "ButtonOver", "message": "in the server's words"}
	})
	b.Env["EDITOR"] = testhelpers.Editor(t, " line")
	code, stderr := b.act(t, []step{
		{"Name (optional)", "Ada" + enter},
		{"City (optional)", enter},
		{"write it in the editor", "e"},
		{"Bob", down + enter},
		{"What next?", enter},
		{"Here are your answers", ""},
		{"Name: Ada", ""},
		{"First line", ""},
		{"Second line", ""},
		{"Who: ", ""},
	})
	assert.Equal(t, exitcode.Conflict, code)
	assert.Contains(t, stderr, "the form can no longer be sent")
	assert.Contains(t, stderr, "the button can no longer be used")
	assert.NotContains(t, stderr, "Ada", "answers are no part of an error")
	assert.Len(t, b.posted, 1, "never sent again")
}

// The other forms that can no longer be sent: over for the server, ended by
// something else than a submission, or gone.
func TestFormOver(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{input("text", "name", "Name", nil)}, send(nil))
	for name, c := range map[string]struct {
		kind string
		now  object
		gone bool
	}{
		"over":     {kind: "FormOver"},
		"canceled": {kind: "Conflict", now: state("canceled", 0, nil)},
		"gone":     {kind: "Conflict", gone: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var b *bot
			b = newBot(t, state("open", 0, object{"form": f}), func(int, object) (int, object) {
				if c.now != nil {
					b.now = c.now
				}
				if c.gone {
					b.Answer("GET /forms/"+formID, http.StatusNotFound, object{"type": "NotFound", "message": "none"})
				}
				return http.StatusConflict, object{"type": c.kind, "message": "in the server's words"}
			})
			code, stderr := b.act(t, []step{
				{"Name (optional)", "Ada" + enter}, {"What next?", enter},
				{"Here are your answers", ""}, {"Name: Ada", ""},
			})
			assert.Equal(t, exitcode.Conflict, code)
			assert.Contains(t, stderr, "the form can no longer be sent")
			assert.Len(t, b.posted, 1)
		})
	}
}

// What is refused for now only, or by a server that doesn't say why, keeps
// the form and the answers: the person sends them again.
func TestRefusedForNow(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{input("text", "name", "Name", nil)}, send(nil))
	for kind, said := range map[string]string{
		"BotUnavailable": "your answers are kept: try again later",
		"Conflict":       "in the server's words",
		"SomethingNew":   "in the server's words",
	} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			b := newBot(t, state("open", 0, object{"form": f}), func(n int, _ object) (int, object) {
				if n == 1 {
					return http.StatusConflict, object{"type": kind, "message": "in the server's words"}
				}
				return ends(nil)(1, nil)
			})
			code, stderr := b.act(t, []step{
				{"Name (optional)", "Ada" + enter}, {"What next?", enter},
				{said, ""}, {"What next?", enter}, {"Booked", ""},
			})
			require.Equal(t, exitcode.OK, code, stderr)
			assert.NotContains(t, b.dialog.Text(), "no longer")
			require.Len(t, b.posted, 2)
			assert.Equal(t, b.posted[0], b.posted[1], "the same number and answers")
		})
	}
}

// The bot replaces its button once the form is done: its person still gets
// the end, and what it opens.
func TestButtonReplaced(t *testing.T) {
	t.Parallel()
	b := newBot(t, state("open", 0, object{"form": form("Visit", nil, send(nil))}), nil)
	done := ends(object{"open": object{"type": "page", "id": formID}})
	b.answer = func(n int, body object) (int, object) {
		b.actions = list{object{"name": says("Form filled, thanks"), "disabled": true}}
		return done(n, body)
	}
	code, stderr := b.act(t, []step{{"What next?", enter}, {"Booked", ""}, {"open in bp", "o"}})
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, []string{"show", formID}, b.shown)

	code, stderr = b.act(t, nil)
	assert.Equal(t, exitcode.Conflict, code)
	assert.Contains(t, stderr, "the button 1 is disabled")
	assert.Len(t, b.posted, 1)
}

// A button for people only asks, whatever --yes says, which answers its
// own question.
func TestAgree(t *testing.T) {
	t.Parallel()
	f := form("Visit", nil, send(object{"people_only": true, "confirm": says("Really sign?"), "style": "danger"}))
	b := newBot(t, state("open", 0, object{"form": f}), ends(nil))
	code, stderr := b.act(t, []step{
		{"⚠ Send it (for people only)", enter},
		{"Press it yourself?", "n"},
		{"What next?", enter},
		{"Press it yourself?", "y"},
		{"Really sign?", "n"},
		{"What next?", enter},
		{"Press it yourself?", "y"},
		{"Really sign?", "y"},
		{"Booked", ""},
	})
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Len(t, b.posted, 1)

	b = newBot(t, state("open", 0, object{"form": f}), ends(nil))
	code, stderr = b.act(t, []step{{"What next?", enter}, {"Press it yourself?", "y"}, {"Booked", ""}}, "--yes")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.NotContains(t, b.dialog.Text(), "Really sign?")

	b = newBot(t, state("open", 0, object{"form": f}), ends(nil))
	code, stderr = b.run(t, []step{{"Press it yourself?", "n"}}, "--yes", "forms", "submit", formID, "send")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "nothing done")
	assert.Empty(t, b.posted)
}

// The pickers show what the person sees, but the encrypted chats, and the
// labels of the project of the form.
func TestPickers(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{
		input("member", "who", "Who", object{"multiple": true, "required": true}),
		input("chat", "chat", "Chat", object{"required": true, "value": sealed}),
		input("label", "label", "Label", object{"project": testhelpers.StoreID, "required": true}),
		input("project", "project", "Project", nil),
		input("page", "page", "Page", nil),
	}, send(nil))
	b := newBot(t, state("open", 0, object{"form": f}), ends(nil))
	b.Answer("GET /chats/", http.StatusOK, object{"list": list{
		chat(sealed, "secrets", "private"), chat(openChat, "design", "public"),
	}})
	b.Answer("GET /chats/directory", http.StatusOK, object{"list": list{
		with(chat(chatID, "general", "public"), object{"is_member": false}),
	}})
	b.Answer("GET /documents/tree", http.StatusOK, object{"folders": list{}, "documents": list{}})
	code, stderr := b.act(t, []step{
		{"Bob", enter},
		{"Who: an answer is required", ""},
		{"Bob", down + " " + enter},
		{"Who: Bob", ""},
		{"Chat: what was chosen is unavailable", ""},
		{"#general", down + enter},
		{"Chat: #general", ""},
		{"priority::high", enter},
		{"Label: priority::high", ""},
		{"Project (optional)", down + enter},
		{"Project: Store", ""},
		{"Page (optional): there is nothing you can choose", ""},
		{"What next?", enter},
		{"Booked", ""},
	})
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, object{
		"who": list{testhelpers.BobID}, "chat": chatID, "label": testhelpers.HighID, "project": testhelpers.StoreID,
	}, values(t, b.posted[0]))
	assert.NotContains(t, b.dialog.Text(), "secrets")
}

// A long text is written in the editor.
func TestMultiline(t *testing.T) {
	t.Parallel()
	f := form("Visit", list{input("multiline", "note", "Note", object{"value": "First"})}, send(nil))
	b := newBot(t, state("open", 0, object{"form": f}), ends(nil))
	b.Env["EDITOR"] = testhelpers.Editor(t, " and second")
	code, stderr := b.act(t, []step{{"write it in the editor", "e"}, {"What next?", enter}, {"Booked", ""}})
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, object{"note": "First and second"}, values(t, b.posted[0]))
}

// The bot never gave the form, or bp doesn't know it.
func TestNoForm(t *testing.T) {
	t.Parallel()
	b := newBot(t, state("failed", 0, object{"failure": "timeout"}), ends(nil))
	code, stderr := b.act(t, nil)
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "Acme gave no form")

	f := form("Visit", nil, send(nil))
	f["version"] = 2
	b = newBot(t, state("open", 0, object{"form": f}), ends(nil))
	code, stderr = b.act(t, nil)
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "update bp")
	assert.NotContains(t, b.dialog.Text(), "Visit")
}
