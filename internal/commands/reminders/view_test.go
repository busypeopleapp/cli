package reminders_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/reminders"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/paging"
	"busypeople.tech/cli/internal/testhelpers"
)

// watched is a view whose screen can be read while it runs.
type watched struct {
	view   *reminders.View
	mu     *sync.Mutex
	screen *string
}

func (w watched) Init() tea.Cmd { return w.view.Init() }

func (w watched) View() tea.View { return w.view.View() }

func (w watched) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := w.view.Update(msg)
	text := ansi.Strip(w.view.View().Content)
	w.mu.Lock()
	defer w.mu.Unlock()
	*w.screen = text
	return w, cmd
}

// user types in the view, and waits for what it shows.
type user struct {
	t *testing.T
	p *tea.Program
	w watched
}

func (u *user) press(code rune) {
	k := tea.Key{Code: code}
	if code >= ' ' && code < 0x7f {
		k.Text = string(code)
	}
	u.p.Send(tea.KeyPressMsg(k))
}

func (u *user) sees(texts ...string) string {
	u.t.Helper()
	read := func() string {
		u.w.mu.Lock()
		defer u.w.mu.Unlock()
		return *u.w.screen
	}
	for _, text := range texts {
		if !assert.Eventually(u.t, func() bool { return strings.Contains(read(), text) }, 5*time.Second,
			10*time.Millisecond) {
			u.t.Fatalf("%q is not in:\n%s", text, read())
		}
	}
	return read()
}

func probe(t *testing.T, do func(u *user)) app.CommandFunc {
	t.Helper()
	return func(st *app.State) *cli.Command {
		return &cli.Command{Name: "probe", Action: func(ctx context.Context, _ *cli.Command) error {
			st.Locale.SetLocalDates(true)
			v, err := reminders.NewView(ctx, st, testhelpers.TUIEnv(t), paging.Options{All: true}, nil)
			if err != nil {
				return err
			}
			w := watched{view: v, mu: &sync.Mutex{}, screen: new("")}
			p := tea.NewProgram(w, tea.WithInput(nil), tea.WithOutput(&bytes.Buffer{}), tea.WithWindowSize(100, 24),
				tea.WithoutSignals())
			done := make(chan error, 1)
			go func() {
				_, errRun := p.Run()
				done <- errRun
			}()
			do(&user{t: t, p: p, w: w})
			p.Quit()
			return <-done
		}}
	}
}

// chatShown stands in for bp chat: it says which chat it was given.
func chatShown(st *app.State) *cli.Command {
	return &cli.Command{Name: "chat", Action: func(_ context.Context, cmd *cli.Command) error {
		return st.Printer.Message(nil, "Chat shown: "+cmd.Args().First())
	}}
}

func TestViewDetails(t *testing.T) {
	t.Parallel()
	var opened string
	f := testhelpers.SignIn(t, probe(t, func(u *user) {
		u.sees("Call Ada", "Release plan", "enter details", "x off")
		u.press(tea.KeyEnter)
		screen := u.sees(
			"About the plan",
			"And the date",
			"Chat",
			"#general",
			"o open in bp",
			"w open on the web",
			"e edit",
			"d done",
			"x off",
		)
		assert.Contains(t, screen, "q back")
		assert.Regexp(t, `^Call Ada *\n *\nId `, screen, "its title, set apart")
		assert.Regexp(t, `Link .*\n *\nDescription +About the plan *\n +And the date`, screen, "its description, last")
		assert.NotContains(t, screen, "Title")
		assert.Contains(t, screen, "Wednesday, January 2, 2030 at 9:30 AM")

		u.press('o')
		u.sees("Chat shown: " + chat)
		u.press('w')
		u.sees("Opened http://team.example.com/chats/" + chat)
		assert.Equal(t, "http://team.example.com/chats/"+chat, opened)
		u.press('d')
		u.sees("Marked done: Call Ada", "d not done")
		u.press('x')
		u.sees("Turned off: Call Ada", "x back on")

		u.press('q')
		u.sees("Release plan", "enter details")
		u.press(tea.KeyDown)
		u.press(tea.KeyEnter)
		screen = u.sees("/docs/"+page+"/open", "o open in bp")
		assert.NotContains(t, screen, "e edit", "it follows its page")
		assert.NotContains(t, screen, "d done", "nor is a to-do done here")
	}), chatShown)
	f.Sys.OpenURL = func(link string) error { opened = link; return nil }
	call := map[string]any{
		"chat": chat, "chat_name": "general", "note": "Call Ada", "description": "About the plan\nAnd the date",
	}
	var mu sync.Mutex
	f.Answer("GET /documents/reminders", http.StatusOK, func(r *http.Request) any {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Query().Get("state") != "upcoming" {
			return map[string]any{"list": []any{}}
		}
		return map[string]any{"list": []any{
			mine("chat", call),
			item(other, "todo", map[string]any{
				"user": me, "document": page, "document_name": "Release plan", "due_at": "2030-01-03T08:00:00Z",
			}),
		}}
	})
	f.Answer("GET /chats/"+chat, http.StatusOK, map[string]any{
		"id": chat, "kind": "channel", "visibility": "public", "name": "general",
	})
	f.Answer("PATCH "+oneOf, http.StatusOK, func(*http.Request) any {
		mu.Lock()
		defer mu.Unlock()
		if call["done"] == true { // The second change: turned off.
			call["disabled"] = true
		}
		call["done"] = true
		return mine("chat", call)
	})
	code, _, stderr := f.Run(t, "probe")
	require.Equal(t, exitcode.OK, code, stderr)
}
