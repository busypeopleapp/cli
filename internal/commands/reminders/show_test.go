package reminders_test

import (
	"bytes"
	"context"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/chats"
	"busypeople.tech/cli/internal/commands/e2ee"
	"busypeople.tech/cli/internal/commands/reminders"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/testhelpers"
)

const (
	me      = testhelpers.UserID
	block   = "0199e000-0000-7000-8000-000000000020"
	message = "0199e000-0000-7000-8000-000000000021"
	reply   = "0199e000-0000-7000-8000-000000000022"
	site    = "http://team.example.com"
	oneOf   = "/documents/reminders/" + reminder
)

// mine is a reminder the user set for themselves, from a chat or alone.
func mine(source string, extra map[string]any) map[string]any {
	r := item(reminder, source, map[string]any{
		"user": me, "created_by": me, "time": "09:30", "zone": "Europe/Paris", "due_at": "2030-01-02T08:30:00Z",
	})
	maps.Copy(r, extra)
	return r
}

// signedIn is bp in Paris, whose server gives the reminder r alone, the
// channel general and Bob.
func signedIn(t *testing.T, r map[string]any) *testhelpers.SignedIn {
	t.Helper()
	f := testhelpers.SignIn(t, reminders.Command)
	f.Env["TZ"] = "Europe/Paris"
	f.Answer("GET "+oneOf, http.StatusOK, r)
	f.Answer("GET /chats/"+chat, http.StatusOK, map[string]any{
		"id": chat, "kind": "channel", "visibility": "public", "name": "general",
	})
	f.Answer("GET /workspaces/members_batch", http.StatusOK, map[string]any{"list": []any{
		map[string]any{"user_id": bob, "email": "bob@example.com", "first_name": "Bob", "last_name": "Martin"},
	}})
	return f
}

func said(id, body string, extra map[string]any) map[string]any {
	m := map[string]any{
		"id": id, "chat": chat, "seq": 42, "author": bob, "kind": "text", "body": body,
		"created_at": "2026-12-20T10:00:00Z", "thread_root": nil,
	}
	maps.Copy(m, extra)
	return m
}

func TestShowPage(t *testing.T) {
	t.Parallel()
	f := signedIn(t, item(reminder, "mention", map[string]any{
		"user": me, "document": page, "document_name": "Release plan", "block": block,
	}))
	code, stdout, stderr := f.Run(t, "reminders", "show", reminder)
	require.Equal(t, exitcode.OK, code, stderr)
	link := site + "/docs/" + page + "/open#block-" + block
	assert.Contains(
		t,
		stdout,
		"Title: Release plan\nId: "+reminder+"\nWhen: 2030-01-02\nTime zone: the one of my profile\n",
	)
	assert.Contains(t, stdout, "State: upcoming\nPage: Release plan\nLink: "+link+"\n")
	assert.NotContains(t, stdout, "Set by", "nobody set the reminder of a page")

	code, stdout, stderr = f.Run(t, "rem", "view", reminder, "--jq", ".link")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.JSONEq(t, `{"kind":"page","name":"Release plan","url":"`+link+`"}`, stdout)

	var opened string
	f.Sys.OpenURL = func(link string) error { opened = link; return nil }
	code, _, stderr = f.Run(t, "rem", "show", reminder, "--web")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, link, opened)
}

func TestShowDescription(t *testing.T) {
	t.Parallel()
	description := "Ask for:\r\n\n  - the \x1b[31mred\x1b[0m one\x07\n  - \u202ethe bill\x1b]0;title"
	f := signedIn(t, mine("note", map[string]any{"note": "Call\x1b[2J Ada", "description": description, "user": bob}))
	code, stdout, stderr := f.Run(t, "rem", "show", reminder)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(
		t,
		stdout,
		"Title: Call Ada\nId: "+reminder+"\nWhen: 2030-01-02 09:30\n",
	)
	assert.Contains(t, stdout, "Time zone: Europe/Paris\n")
	assert.Contains(t, stdout, "Set by: me\nFor: Bob Martin\nDescription: Ask for:\n\n  - the red one\n  - the bill\n")
	assert.NotContains(t, stdout, "Link", "it stands alone")

	code, stdout, stderr = f.Run(t, "rem", "show", reminder, "--jq", ".description, .link")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, `"Ask for:\r\n\n  - the \u001b[31mred`, "whole, as the server gives it")
	assert.True(t, strings.HasSuffix(stdout, "null\n"), stdout)
}

func TestShowChat(t *testing.T) {
	t.Parallel()
	f := signedIn(t, mine("chat", map[string]any{"chat": chat, "chat_name": "general", "created_by": bob}))
	code, stdout, stderr := f.Run(t, "rem", "show", reminder)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Title: #general\n")
	assert.Contains(t, stdout, "Set by: Bob Martin\nChat: #general\nLink: "+site+"/chats/"+chat+"\n")

	// The other person of a direct chat, and a chat left since.
	f.Answer("GET /chats/"+chat, http.StatusOK, map[string]any{
		"id": chat, "kind": "direct", "visibility": "public", "name": nil, "peer": bob,
	})
	_, stdout, _ = f.Run(t, "rem", "show", reminder)
	assert.Contains(t, stdout, "Chat: Bob Martin\n")
	f.Answer("GET /chats/"+chat, http.StatusNotFound, map[string]any{"type": "NotFound", "message": "no"})
	code, stdout, stderr = f.Run(t, "rem", "show", reminder)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Chat: #general\n")
}

func TestShowMessage(t *testing.T) {
	t.Parallel()
	f := signedIn(t, mine("chat", map[string]any{"chat": chat, "message": message, "note": "Review"}))
	messages := "GET /chats/" + chat + "/messages"
	gives := func(m map[string]any) {
		f.Answer(messages, http.StatusOK, map[string]any{"list": []any{m}})
	}
	show := func() string {
		code, stdout, stderr := f.Run(t, "rem", "show", reminder)
		require.Equal(t, exitcode.OK, code, stderr)
		return stdout
	}
	at := "Link: " + site + "/chats/" + chat

	gives(said(message, "Can you\nreview <@"+bob+">?\x1b[2J "+strings.Repeat("long ", 40), nil))
	stdout := show()
	assert.Contains(t, stdout, "Chat: #general\nMessage: Bob Martin: Can you review @Bob Martin? long")
	assert.Contains(t, stdout, "…\n"+at+"?message="+message+"\n")
	for _, c := range f.Calls() {
		if c.Path == "/chats/"+chat+"/messages" {
			assert.Contains(t, c.Query, "around="+message)
		}
	}

	// A reply: the server gives the first message of its thread instead.
	first := said(reply, "The plan", nil)
	gives(first)
	f.Answer(messages+"/"+reply+"/thread", http.StatusOK, map[string]any{
		"root": first, "replies": []any{said(message, "Agreed", map[string]any{"thread_root": reply})},
	})
	stdout = show()
	assert.Contains(t, stdout, "Message: Bob Martin: Agreed\n"+at+"?message="+reply+"&thread="+reply+"\n")

	// Deleted, or refused: the chat alone.
	gives(said(message, "", map[string]any{"deleted_at": "2026-12-21T10:00:00Z"}))
	stdout = show()
	assert.Contains(t, stdout, "Chat: #general\n"+at+"\n")
	assert.NotContains(t, stdout, "Message")
	f.Answer(messages, http.StatusNotFound, map[string]any{"type": "NotFound", "message": "no"})
	assert.Contains(t, show(), "Chat: #general\n"+at+"\n")
}

// The message of a private chat is opened on this machine; one that can't be
// leaves its chat, and says why on stderr.
func TestShowPrivateMessage(t *testing.T) {
	t.Parallel()
	f := testhelpers.SignIn(t, e2ee.Command, chats.Command, reminders.Command)
	p := f.Instance.PrivateChats(f.Instance.E2EE())
	peer := p.Peer(uuid.MustParse(testhelpers.BobID))
	f.Sys.Stdin = "four words nobody guesses\n"
	for _, args := range [][]string{
		{"e2ee", "setup", "--name", "laptop", "--stdin"}, {"ch", "dm", "bob@example.com"},
	} {
		code, _, stderr := f.Run(t, args...)
		require.Equal(t, exitcode.OK, code, stderr)
	}
	c := p.Chats[0]
	peer.Follow(c)
	root := peer.Say(c, `{"body":"The secret plan"}`)
	answer := peer.Say(c, `{"body":"Burn it"}`, root)
	about := func(id uuid.UUID) {
		f.Answer("GET "+oneOf, http.StatusOK, mine("chat", map[string]any{"chat": c.ID, "message": id}))
	}
	at := "Link: " + site + "/chats/" + c.ID.String()

	about(root)
	code, stdout, stderr := f.Run(t, "rem", "show", reminder)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Chat: Bob Martin\nMessage: Bob Martin: The secret plan\n"+at+"?message="+root.String())
	about(answer)
	code, stdout, stderr = f.Run(t, "rem", "show", reminder)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Message: Bob Martin: Burn it\n")

	code, stdout, stderr = f.OtherMachine(t).Run(t, "rem", "show", reminder)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Chat: Bob Martin\n"+at+"\n")
	assert.NotContains(t, stdout, "Message")
	assert.NotEmpty(t, stderr)
}

func TestShowErrors(t *testing.T) {
	t.Parallel()
	f := signedIn(t, nil)
	f.Answer("GET "+oneOf, http.StatusNotFound, map[string]any{"type": "NotFound", "message": "no"})
	code, _, stderr := f.Run(t, "rem", "show", reminder)
	assert.Equal(t, exitcode.NotFound, code)
	assert.Contains(t, stderr, "bp rem ls")
	for _, args := range [][]string{{"rem", "show"}, {"rem", "show", "nope"}, {"rem", "show", reminder, other}} {
		code, _, _ = f.Run(t, args...)
		assert.Equal(t, exitcode.Usage, code, args)
	}
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := signedIn(t, nil)
	f.Answer("GET /documents/reminders", http.StatusOK, func(r *http.Request) any {
		if r.URL.Query().Get("state") != "upcoming" {
			return map[string]any{"list": []any{}}
		}
		return map[string]any{"list": []any{
			mine("note", map[string]any{"note": "Call Ada"}),
			item(page, "mention", map[string]any{"document": page, "document_name": "Release plan"}),
		}}
	})
	f.Answer("GET /documents/reminders/others", http.StatusOK, map[string]any{"list": []any{
		item(other, "note", map[string]any{"note": "Review"}),
	}})
	code, stdout, stderr := f.Run(t, "reminders", "show", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	for _, want := range []string{"Call Ada", "Release plan", "Review"} {
		assert.Contains(t, stdout, want)
	}
	code, stdout, stderr = f.Run(t, "reminders", "edit", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stdout, "Call Ada")
	assert.NotContains(t, stdout, "Release plan", "the reminder of a page follows it")
	assert.NotContains(t, stdout, "Review")
}

func TestShowInteractive(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	f := testhelpers.SignIn(t, func(st *app.State) *cli.Command {
		return &cli.Command{Name: "interactive", Action: func(context.Context, *cli.Command) error {
			p, err := output.New(&out, output.Options{Terminal: true, NoColor: true, Locale: st.Locale})
			if err != nil {
				return err
			}
			st.Printer = p
			st.Locale.SetLocalDates(true)
			return reminders.Command(st).Run(t.Context(), []string{"reminders", "show", reminder})
		}}
	})
	f.Env["TZ"], f.Env["LC_ALL"] = "Europe/Paris", "fr_FR"
	f.Answer("GET "+oneOf, http.StatusOK, mine("note", map[string]any{
		"note": "Appeler Ada", "description": "Le plan", "date": "2026-12-31", "time": nil,
		"due_at": time.Date(2026, 12, 31, 9, 0, 0, 0, time.Local).Format(time.RFC3339),
	}))
	code, _, stderr := f.Run(t, "interactive")
	require.Equal(t, exitcode.OK, code, stderr)
	text := ansi.Strip(out.String())
	assert.Regexp(t, "^Appeler Ada\n\nId ", text)
	assert.Contains(t, text, "Quand           jeudi 31 décembre 2026\n")
	assert.NotContains(t, text, "Ici", "it is the same here")
	assert.Regexp(t, "moi\n\nDescription +Le plan\n$", text)
}
