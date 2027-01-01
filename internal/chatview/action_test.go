package chatview_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/testhelpers"
)

func action(name string, target, more map[string]any) map[string]any {
	a := map[string]any{"name": map[string]any{"en_US": name}, "target": target}
	maps.Copy(a, more)
	return a
}

// withActions is general, whose last message has buttons.
func withActions(admin bool) *server {
	s := general()
	s.admin = admin
	s.add(5, bobID, "Ready", map[string]any{"payload": map[string]any{"actions": []any{
		action("Approve", map[string]any{"type": "callback", "key": "approve"}, nil),
		action("Old", map[string]any{"type": "reminders"}, map[string]any{"expires_at": "2026-01-05T10:00:00Z"}),
		action("Settings", map[string]any{"type": "integration"}, nil),
		action("Site", map[string]any{"type": "url", "url": "https://example.com/a"}, nil),
	}}})
	return s
}

func TestButtons(t *testing.T) {
	t.Parallel()
	s := withActions(false)
	with(t, s, func(u *user) {
		screen := u.screen()
		assert.Contains(t, screen, "[1] Approve → tells the bot")
		assert.Contains(t, screen, "[2] Old → my reminders · expired on Jan 5,")
		assert.Contains(t, screen, "[4] Site →")
		assert.Contains(t, screen, "https://example.com/a")
		assert.NotContains(t, screen, "Settings", "for admins")
		assert.Empty(t, s.opened)

		const hint = "press a to use a button"
		assert.NotContains(t, screen, hint, "none is selected")
		u.press(tea.KeyEscape)
		assert.Contains(t, u.screen(), hint)
		u.press(tea.KeyUp)
		assert.NotContains(t, u.screen(), hint, "the one selected has no button")
		u.press(tea.KeyDown)
		assert.Contains(t, u.screen(), hint)
		u.press('i')
		assert.NotContains(t, u.screen(), hint)

		s.calls = nil
		u.press(tea.KeyEscape, 'a')
		assert.Contains(t, u.screen(), "Button: 1 Approve  4 Site")
		u.press('1')
		assert.Equal(t, "POST /messages/"+id(5)+"/actions approve", s.calls[0])
		assert.Contains(t, u.screen(), "button 1 of the message 5 used: Approve")

		u.press('a', '4')
		assert.Equal(t, []string{"https://example.com/a"}, s.opened)
		assert.Contains(t, u.screen(), "Opened https://example.com/a")

		// A number alone, Esc, and a button that doesn't work do nothing.
		s.calls = nil
		u.press('1', 'a', tea.KeyEscape, '1', 'a', '3')
		assert.Contains(t, u.screen(), "for the admins")
		u.press('a', '2')
		assert.Contains(t, u.screen(), "expired on")
		assert.NotContains(t, s.calls, "POST /messages/"+id(5)+"/actions approve")
		assert.Len(t, s.opened, 1)

		u.press(tea.KeyUp, 'a')
		assert.Contains(t, u.screen(), "this message has no button to use")
	})
}

// The chat says why the server refused a button.
func TestButtonRefused(t *testing.T) {
	t.Parallel()
	for kind, want := range map[string]string{
		"ButtonOver":     "the button can no longer be used",
		"BotUnavailable": "the bot doesn't answer right now, or was removed from the channel",
		"Conflict":       "in the server's words",
	} {
		s := withActions(false)
		s.refusal = kind
		with(t, s, func(u *user) {
			u.press(tea.KeyEscape, 'a', '1')
			assert.Contains(t, u.screen(), want)
		})
	}
}

// A disabled button shows, and can't be chosen.
func TestDisabledButton(t *testing.T) {
	t.Parallel()
	thanks := map[string]any{"name": map[string]any{"en_US": "Form filled, thanks"}, "disabled": true}
	s := general()
	s.add(5, bobID, "Ready", map[string]any{"payload": map[string]any{"actions": []any{
		action("Go", map[string]any{"type": "callback", "key": "go"}, nil), thanks,
		action("Site", map[string]any{"type": "url", "url": "https://example.com/a"}, nil),
	}}})
	with(t, s, func(u *user) {
		assert.Contains(t, u.screen(), "[2] Form filled, thanks (disabled)")
		s.calls = nil
		u.press(tea.KeyEscape, 'a')
		assert.Contains(t, u.screen(), "Button: 1 Go  3 Site")
		u.press('2')
		assert.Contains(t, u.screen(), "the button 2 is disabled")
		assert.NotContains(t, strings.Join(s.calls, "\n"), "POST /messages/"+id(5))
	})

	s = general()
	s.add(5, bobID, "Ready", map[string]any{"payload": map[string]any{"actions": []any{thanks}}})
	with(t, s, func(u *user) {
		u.press(tea.KeyEscape)
		assert.NotContains(t, u.screen(), "press a to use a button")
		u.press('a')
		assert.Contains(t, u.screen(), "this message has no button to use")
	})
}

// What bp can show asks where to open: in bp, or on the web.
func TestButtonPlaces(t *testing.T) {
	t.Parallel()
	s := general()
	s.add(5, bobID, "Ready", map[string]any{"payload": map[string]any{"actions": []any{
		action("Notes", map[string]any{"type": "page", "id": id(700)}, nil),
		action("Design", map[string]any{"type": "chat", "id": designID}, nil),
	}}})
	with(t, s, func(u *user) {
		const asked = "Notes: o open in bp  w open on the web"
		u.press(tea.KeyEscape, 'a', '1')
		assert.Contains(t, u.screen(), asked)
		assert.Empty(t, s.opened)
		u.press(tea.KeyEscape)
		assert.NotContains(t, u.screen(), asked)
		assert.Empty(t, s.opened)

		u.press('a', '1', 'w')
		require.Len(t, s.opened, 1)
		assert.Contains(t, s.opened[0], "/docs/"+id(700)+"/open")
		assert.Empty(t, s.shown)

		u.press('a', '1')
		u.handOver('o')
		assert.Equal(t, []string{"show", id(700)}, s.shown)
		assert.Contains(t, u.screen(), "Page shown", "what the command said")
		assert.Contains(t, u.screen(), "Lunch?", "back in the chat")

		u.press('a', '2', 'o')
		assert.NotContains(t, u.screen(), "Lunch?")
		u.press([]rune("Hi")...)
		assert.Contains(t, u.screen(), "Hi", "ready to write in it")
		assert.Len(t, s.opened, 1)
	})
}

// The form of a button is filled in on the terminal, then what its end
// opens is asked as for a button.
func TestButtonForm(t *testing.T) {
	t.Parallel()
	s := general()
	s.add(5, bobID, "Ready", map[string]any{"payload": map[string]any{"actions": []any{
		action("Book", map[string]any{"type": "form", "key": "visit"}, nil),
	}}})
	text := func(text string) map[string]any { return map[string]any{"en_US": text} }
	form := map[string]any{
		"id": id(600), "state": "open", "submission": 0, "time_zone": "UTC", "expires_at": "2027-01-04T10:30:00Z",
		"integration": map[string]any{"id": id(601), "name": "Acme"},
		"form": map[string]any{"version": 1, "title": text("Visit"), "groups": []any{
			map[string]any{"items": []any{map[string]any{"type": "text", "id": "name", "label": text("Name")}}},
			map[string]any{"items": []any{map[string]any{"type": "submit", "id": "send", "label": text("Send")}}},
		}},
	}
	s.forms = func(sent bool) any {
		if sent {
			return map[string]any{
				"id": id(600), "state": "done", "submission": 1, "message": text("Booked"),
				"open": map[string]any{"type": "chat", "id": designID}, "expires_at": "2027-01-04T10:30:00Z",
			}
		}
		return form
	}
	with(t, s, func(u *user) {
		assert.Contains(t, u.screen(), "[1] Book → a form to fill in")
		u.press(tea.KeyEscape, 'a')
		d := testhelpers.NewDialog(t)
		played := d.Play(t, [2]string{"Name (optional)", "\x1b"})
		u.handOverTo('1', d.In, d.Out)
		played()
		assert.Contains(t, u.screen(), "it stays open")

		u.press('a')
		d = testhelpers.NewDialog(t)
		played = d.Play(t, [2]string{"Name (optional)", "Ada\r"}, [2]string{"What next?", "\r"})
		u.handOverTo('1', d.In, d.Out)
		played()
		assert.Contains(t, u.screen(), "Booked: o open in bp  w open on the web")
		assert.Contains(t, u.screen(), "Lunch?")
		u.press('o')
		assert.NotContains(t, u.screen(), "Lunch?", "design is open")
	})

	// The answers stay on the screen until the person goes back.
	s.refusal = "ButtonOver"
	with(t, s, func(u *user) {
		u.press(tea.KeyEscape, 'a')
		d := testhelpers.NewDialog(t)
		played := d.Play(t, [2]string{"Name (optional)", "Ada\r"}, [2]string{"What next?", "\r"},
			[2]string{"Here are your answers", ""}, [2]string{"Name: Ada", ""}, [2]string{"Go back", "\r"})
		u.handOverTo('1', d.In, d.Out)
		played()
		assert.Contains(t, u.screen(), "the form can no longer be sent")
		assert.Contains(t, u.screen(), "Lunch?", "back in the chat")
	})
}

// o opens in bp and w in the browser, in every part of the view.
func TestOpenKeys(t *testing.T) {
	t.Parallel()
	s := general()
	with(t, s, func(u *user) {
		u.press(tea.KeyEscape, 'w')
		require.Len(t, s.opened, 1)
		assert.Contains(t, s.opened[0], "/chats/"+generalID)
		u.press('o')
		assert.Contains(t, u.screen(), "Thread of 4 in #general")

		u.press(tea.KeyEscape, tea.KeyEscape, tea.KeyEscape) // To the thread's messages, the chat's, the list.
		u.press('j', 'w')
		require.Len(t, s.opened, 2)
		assert.Contains(t, s.opened[1], "/chats/"+designID)
		u.press('o')
		assert.NotContains(t, u.screen(), "Lunch?", "design is open")
		assert.Len(t, s.opened, 2)
	})
}

func TestAdminButtons(t *testing.T) {
	t.Parallel()
	with(t, withActions(true), func(u *user) {
		assert.Contains(t, u.screen(), "[3] Settings → the integration's page")
	})
}

// The buttons used are those that were on the screen.
func TestButtonsChanged(t *testing.T) {
	t.Parallel()
	s := withActions(false)
	with(t, s, func(u *user) {
		u.press(tea.KeyEscape, 'a')
		s.find(id(5))["payload"] = map[string]any{"actions": []any{
			action("Other", map[string]any{"type": "callback", "key": "other"}, nil),
		}}
		s.calls = nil
		u.press('1')
		assert.Equal(t, "POST /messages/"+id(5)+"/actions approve", s.calls[0])
	})
}

func TestOnlySends(t *testing.T) {
	t.Parallel()
	s := general()
	s.onlySends = true
	with(t, s, func(u *user) {
		assert.NotContains(t, u.screen(), "This bot only sends")
		u.alt(tea.KeyDown)
		u.alt(tea.KeyDown)
		assert.Contains(t, u.screen(), "This bot only sends messages")
		s.calls = nil
		u.press([]rune("Hi")...)
		u.press(tea.KeyEnter)
		u.v.Update(tea.PasteMsg{Content: "pasted"})
		assert.NotContains(t, u.screen(), "Hi ")
		assert.Empty(t, s.calls)

		// The messages are still browsed, not answered.
		u.press(tea.KeyEscape)
		u.press('r')
		assert.Contains(t, u.screen(), "you can't write to it")

		u.alt(tea.KeyUp)
		assert.NotContains(t, u.screen(), "This bot only sends")
		assert.NotContains(t, u.screen(), "pasted")
	})
}

// docs stands in for bp docs, run from the view.
func (s *server) docs(st *app.State) *cli.Command {
	return &cli.Command{Name: "docs", Action: func(_ context.Context, cmd *cli.Command) error {
		s.shown = cmd.Args().Slice()
		return st.Printer.Message(nil, "Page shown")
	}}
}

// handOver presses a key that hands the terminal over: a program runs what
// it starts, then gives the view what follows.
func (u *user) handOver(code rune) {
	u.handOverTo(code, strings.NewReader(""), io.Discard)
}

// handOverTo is handOver with a terminal, for what asks something.
func (u *user) handOverTo(code rune, in io.Reader, out io.Writer) {
	_, cmd := u.v.Update(tea.KeyPressMsg{Code: code, Text: string(code)})
	h := &handing{cmd: cmd}
	_, err := tea.NewProgram(h, tea.WithInput(in), tea.WithOutput(out),
		tea.WithContext(u.t.Context())).Run()
	require.NoError(u.t, err)
	u.run(func() tea.Msg { return h.done })
}

// handing runs cmd until the view's message that it is done.
type handing struct {
	cmd  tea.Cmd
	done tea.Msg
}

func (h *handing) Init() tea.Cmd { return h.cmd }

func (*handing) View() tea.View { return tea.NewView("") }

func (h *handing) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch fmt.Sprintf("%T", msg) {
	case "chatview.doneMsg", "chatview.filledMsg":
	default:
		return h, nil
	}
	h.done = msg
	return h, tea.Quit
}

// serveActions answers the buttons of the messages of general.
func (s *server) serveActions(f *testhelpers.SignedIn) {
	refused := func(w http.ResponseWriter) bool {
		if s.refusal == "" {
			return false
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{"type": s.refusal, "message": "in the server's words"})
		return true
	}
	use := s.changing(http.StatusNoContent, func(*http.Request, map[string]any) any { return nil })
	f.Instance.Handle("POST /chats/"+generalID+"/messages/{id}/actions", func(w http.ResponseWriter, r *http.Request) {
		if !refused(w) {
			use(w, r)
		}
	})
	f.Answer("POST /chats/"+generalID+"/messages/{id}/forms", http.StatusOK,
		func(*http.Request) any { return s.forms(false) })
	f.Instance.Handle("POST /forms/{id}/submissions", func(w http.ResponseWriter, _ *http.Request) {
		if refused(w) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(s.forms(true))
	})
	f.Answer("GET /forms/{id}", http.StatusOK, func(*http.Request) any { return s.forms(false) })
	f.Sys.OpenURL = func(link string) error {
		s.opened = append(s.opened, link)
		return nil
	}
}
