package chats

import (
	"context"
	"errors"
	"strings"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// view is the interactive list of the user's chats: Enter shows one, r
// marks it read, m mutes or unmutes it and w opens it in the browser.
type view struct {
	ctx   context.Context //nolint:containedctx // The view's commands call the API.
	o     *opened
	env   tui.Env
	list  func(ctx context.Context) ([]listed, error)
	chats []listed
	table *tui.Table
}

// doneMsg is what an action did, and the chats read again after it when it
// changed them.
type doneMsg struct {
	chats   []listed
	changed bool
	status  string
	err     error
}

// view opens the view on chats, read again with list.
func (o *opened) view(
	ctx context.Context,
	env tui.Env,
	chats []listed,
	list func(ctx context.Context) ([]listed, error),
) error {
	loc := o.st.Locale
	v := &view{ctx: ctx, o: o, env: env, list: list, chats: chats}
	binding := func(k, help string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, help)) }
	v.table = tui.NewTable(env, columns(o.st), v.rows()).Title(loc.Get("Chats")).OnOpen(v.show).Actions(
		tui.Action{Key: binding("r", loc.Get("mark read")), Run: v.read},
		tui.Action{Key: binding("m", loc.Get("mute or unmute")), Run: v.mute},
		tui.Action{Key: binding("w", loc.Get("open in the browser")), Run: v.browse},
	)
	_, err := env.Run(ctx, v)
	if errors.Is(err, tui.ErrAborted) {
		return nil
	}
	return err
}

// Init starts nothing.
func (v *view) Init() tea.Cmd {
	return nil
}

// Update says what an action did, and hands the rest to the table.
func (v *view) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if done, ok := msg.(doneMsg); ok {
		if done.changed {
			v.chats = done.chats
			v.table.SetRows(v.rows())
		}
		if done.err != nil {
			v.table.Update(tui.StatusMsg{Text: done.err.Error(), Level: tui.StatusBad})
		} else {
			v.table.Update(tui.StatusMsg{Text: done.status, Level: tui.StatusGood})
		}
		return v, nil
	}
	_, cmd := v.table.Update(msg)
	return v, cmd
}

// View draws the table.
func (v *view) View() tea.View {
	return v.table.View()
}

func (v *view) rows() [][]string {
	rows := make([][]string, len(v.chats))
	for i := range v.chats {
		rows[i] = row(v.env.Locale, &v.chats[i])
	}
	return rows
}

// show opens the details of a chat in the reader.
func (v *view) show(row int) tea.Cmd {
	c := v.chats[row]
	return v.o.st.Printer.OpenMarkdown(v.ctx, v.env, c.Label, func(ctx context.Context) (string, error) {
		s, err := v.o.details(ctx, &c.ChatsChatOutput)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		for _, f := range fields(v.o.st, s) {
			b.WriteString("- **")
			b.WriteString(f.Label)
			b.WriteString(":** ")
			b.WriteString(strings.ReplaceAll(escape(f.Value), "\n", "\n  - "))
			b.WriteString("\n")
		}
		return b.String(), nil
	}, []string{refs.ShortFilePrefix}, v.o.r.Picture)
}

// read marks a chat read.
func (v *view) read(row int) tea.Cmd {
	return v.act(row, func(ctx context.Context, c *listed) (string, error) {
		_, err := v.o.markRead(ctx, &c.ChatsChatOutput, uuid.Nil)
		return v.o.st.Locale.Get("%s marked read", c.Label), err
	})
}

// mute mutes a chat, or unmutes a muted one.
func (v *view) mute(row int) tea.Cmd {
	return v.act(row, func(ctx context.Context, c *listed) (string, error) {
		muted := c.Membership != nil && c.Membership.Muted
		if _, err := v.o.setPrefs(ctx, c.Id, api.ChatsPatchPrefsInput{Muted: new(!muted)}); err != nil {
			return "", err
		}
		if muted {
			return v.o.st.Locale.Get("%s no longer muted", c.Label), nil
		}
		return v.o.st.Locale.Get("%s muted", c.Label), nil
	})
}

// browse opens a chat in the browser.
func (v *view) browse(row int) tea.Cmd {
	c := v.chats[row]
	return func() tea.Msg {
		link := v.o.r.ChatLink(c.Id).URL
		if v.o.st.OpenURL == nil {
			return doneMsg{status: link}
		}
		return doneMsg{status: v.o.st.Locale.Get("Opened %s", link), err: v.o.st.OpenURL(link)}
	}
}

// act runs do on the chat of row, then reads the list again.
func (v *view) act(row int, do func(ctx context.Context, c *listed) (string, error)) tea.Cmd {
	c := v.chats[row]
	return func() tea.Msg {
		status, err := do(v.ctx, &c)
		if err != nil {
			return doneMsg{err: err}
		}
		chats, err := v.list(v.ctx)
		return doneMsg{chats: chats, changed: err == nil, status: status, err: err}
	}
}

// escape keeps the characters of text Markdown would read as its own.
func escape(text string) string {
	return strings.NewReplacer(
		`\`, `\\`, "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`, "<", `\<`, "#", `\#`,
	).Replace(text)
}
