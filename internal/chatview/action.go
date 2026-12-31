package chatview

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"busypeople.tech/cli/internal/botforms"
	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/formview"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// opening is the button used, while where to open what it leads to is asked.
type opening struct {
	message *api.ChatsMessageOutput
	action  conversation.Action
	// form is that the end of a form leads there, not the button itself.
	form bool
}

// filledMsg is a form that is over, opened by a button of message.
type filledMsg struct {
	message *api.ChatsMessageOutput
	form    *botforms.State
}

// foundMsg is the chat a button leads to, read.
type foundMsg struct{ entry entry }

// usable are the buttons of m that work.
func (v *View) usable(m *api.ChatsMessageOutput) []conversation.Action {
	var list []conversation.Action
	for _, a := range v.text.Shown(m) {
		if a.Usable() {
			list = append(list, a)
		}
	}
	return list
}

// press asks which button of m to use. m is kept as it is on the screen: its
// bot may change the buttons before the number is typed.
func (v *View) press(m *api.ChatsMessageOutput) {
	if len(v.usable(m)) == 0 {
		v.say("", v.env.Locale.Errorf("this message has no button to use"))
		return
	}
	kept := *m
	v.pressing = &kept
}

// pressKey is the key after press: the number of a button uses it, or asks
// where to open what bp can show; anything else uses none.
func (v *View) pressKey(msg tea.KeyPressMsg) tea.Cmd {
	m := v.pressing
	v.pressing = nil
	n, errNumber := strconv.Atoi(msg.String())
	if errNumber != nil || key.Matches(msg, v.keys.Back) {
		return nil
	}
	for _, a := range v.usable(m) {
		if a.Number == n && a.Target == conversation.TargetForm {
			return v.fill(m, n)
		}
		if a.Number == n && a.Viewable() {
			v.opening = &opening{message: m, action: a}
			return nil
		}
	}
	return v.use(m, n)
}

// openKey answers where to open what the button being used leads to: in bp,
// on the web, or, with any other key, nowhere.
func (v *View) openKey(msg tea.KeyPressMsg) tea.Cmd {
	o := v.opening
	v.opening = nil
	places := conversation.Places(v.env.Locale)
	switch {
	case key.Matches(msg, places[1]):
		return v.openWeb(o)
	case !key.Matches(msg, places[0]):
		return nil
	case o.action.Target == conversation.TargetChat:
		return v.goTo(o)
	}
	said := ""
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, _ tui.Env) error {
		a, link, err := v.opens(ctx, o)
		if err != nil {
			return err
		}
		said, err = v.calls.St.RunInside(ctx, a.Command(link)...)
		return err
	}, func(err error) tea.Msg {
		if errors.Is(err, tui.ErrAborted) {
			err = nil
		}
		return doneMsg{status: said, err: err}
	})
}

// opens gives where o leads. A button is used again, as it is now; the end
// of a form was just read.
func (v *View) opens(ctx context.Context, o *opening) (*conversation.Action, *refs.Link, error) {
	if !o.form {
		return v.leads(ctx, o.message, o.action.Number)
	}
	link, err := v.calls.Use(ctx, o.message, &o.action)
	return &o.action, link, err
}

// openWeb opens where o leads in the browser.
func (v *View) openWeb(o *opening) tea.Cmd {
	if !o.form {
		return v.use(o.message, o.action.Number)
	}
	return v.act(func(ctx context.Context) (string, error) {
		_, link, err := v.opens(ctx, o)
		if err != nil {
			return "", err
		}
		return v.opened(*link)
	})
}

// fill hands the terminal to the form of the button n of m, until it is
// over or left.
func (v *View) fill(m *api.ChatsMessageOutput, n int) tea.Cmd {
	var s *botforms.State
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, env tui.Env) error {
		a, err := v.calls.Action(ctx, m, n)
		if err != nil {
			return err
		}
		c := botforms.Client{St: v.calls.St, WS: v.calls.WS, R: v.calls.R}
		if s, err = c.Open(ctx, m.Chat, m.Id, a.Key); err != nil {
			return err
		}
		s, err = (&formview.Filler{Forms: c, Env: env, Wait: botforms.DefaultWait, Inside: true}).Fill(ctx, s)
		return err
	}, func(err error) tea.Msg {
		if err != nil {
			return doneMsg{err: err}
		}
		return filledMsg{message: m, form: s}
	})
}

// filled says how a form ended, then opens what it leads to as a button
// does.
func (v *View) filled(msg filledMsg) tea.Cmd {
	said := formview.Ending(v.env.Locale, msg.form)
	v.say(said, nil)
	a, ok := conversation.Opens(msg.form.Open)
	if !ok {
		return v.refresh()
	}
	a.Name = said
	o := &opening{message: msg.message, action: *a, form: true}
	if a.Viewable() {
		v.opening = o
		return v.refresh()
	}
	return v.openWeb(o)
}

// goTo reads the chat o leads to, for the view to open it.
func (v *View) goTo(o *opening) tea.Cmd {
	return func() tea.Msg {
		a := &o.action
		if !o.form {
			var err error
			if a, err = v.calls.Action(v.ctx, o.message, o.action.Number); err != nil {
				return doneMsg{err: err}
			}
		}
		c, err := v.calls.R.Chat(v.ctx, a.ID.String())
		if err != nil {
			return doneMsg{err: err}
		}
		names := v.calls.R.ChatNames(v.ctx, *c)
		return foundMsg{entry{chat: *c, label: names[c.Id]}}
	}
}

// found opens the chat a button leads to, as the list has it when it is one
// of the user's.
func (v *View) found(msg foundMsg) tea.Cmd {
	e := msg.entry
	if i := v.find(e.chat.Id); i >= 0 {
		e = v.chats[i]
	}
	return tea.Batch(v.enter(e), v.turn(onText))
}

// use uses the button n of m, and opens where it leads in the browser.
func (v *View) use(m *api.ChatsMessageOutput, n int) tea.Cmd {
	return v.act(func(ctx context.Context) (string, error) {
		a, link, err := v.leads(ctx, m, n)
		if err != nil {
			return "", err
		}
		if link == nil {
			return v.env.Locale.Get("button %d of the message %d used: %s", n, m.Seq, a.Name), nil
		}
		return v.opened(*link)
	})
}

// leads uses the button n of m, and gives where it leads; no link when it
// told the bot.
func (v *View) leads(
	ctx context.Context,
	m *api.ChatsMessageOutput,
	n int,
) (*conversation.Action, *refs.Link, error) {
	a, err := v.calls.Action(ctx, m, n)
	if err != nil {
		return nil, nil, err
	}
	link, err := v.calls.Use(ctx, m, a)
	return a, link, err
}

// opened opens link in the browser, and says so; it gives the link when
// there is no browser.
func (v *View) opened(link refs.Link) (string, error) {
	if v.calls.St.OpenURL == nil {
		return link.URL, nil
	}
	return link.Opened(v.env.Locale), v.calls.St.OpenURL(link.URL)
}

// pressable is the line over the text while a button is asked.
func (v *View) pressable() string {
	theme := v.env.Theme
	usable := v.usable(v.pressing)
	names := make([]string, len(usable))
	for i, a := range usable {
		names[i] = theme.Heading().Render(strconv.Itoa(a.Number)) + " " + theme.Faint().Render(a.Name)
	}
	return " " + theme.Heading().Render(v.env.Locale.Get("Button:")) + " " + strings.Join(names, "  ")
}

// places is the line over the text while where to open is asked.
func (v *View) places() string {
	theme := v.env.Theme
	return " " + theme.Heading().Render(v.opening.action.Name+":") + " " +
		tui.Answers(theme, conversation.Places(v.env.Locale)...)
}

// onlySends tells whether the room is a direct chat with a bot that only
// sends messages, as last read with the chats.
func (v *View) onlySends() bool {
	if v.room == nil || v.room.chat.Kind != api.ChatsChatOutputKindDirect || v.room.chat.Peer == nil {
		return false
	}
	p, _ := v.calls.R.Known(*v.room.chat.Peer)
	return p.OnlySends
}

// written are the lines under the messages: the text being written, or why
// none is.
func (v *View) written() []string {
	if !v.onlySends() {
		return strings.Split(v.composer.View(), "\n")
	}
	notice := v.env.Locale.Get("This bot only sends messages: you can read and react to them, and use their buttons.")
	lines := strings.Split(ansi.Wrap(notice, max(v.mainWidth()-2, 10), ""), "\n")
	for i := range lines {
		lines[i] = v.env.Theme.Info().Render(lines[i])
	}
	return lines
}

// noticeKey is a key where the text would be written: it only leaves.
func (v *View) noticeKey(msg tea.KeyPressMsg) tea.Cmd {
	k := v.keys
	switch {
	case key.Matches(msg, k.Next):
		return v.turn(onChats)
	case key.Matches(msg, k.Cancel), key.Matches(msg, k.Prev), key.Matches(msg, k.Up):
		return v.turnToMessages()
	}
	return nil
}

// administer tells whether the user is an admin of the workspace, when list
// has buttons only admins see: they stay hidden when it can't be read.
func (v *View) administer(ctx context.Context, list []api.ChatsMessageOutput) bool {
	if !conversation.ForAdmins(v.env.Locale, list...) {
		return false
	}
	admin, _ := v.calls.R.Administers(ctx)
	return admin
}
