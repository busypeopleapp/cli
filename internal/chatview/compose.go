package chatview

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"strings"

	"busypeople.tech/server/pkg/api"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/richtext"
	"busypeople.tech/cli/internal/tui"
)

// composerRows is the most lines the text being written takes.
const composerRows = 6

// draft is a text being written: what it answers, or the message it
// changes.
type draft struct {
	text  string
	reply *api.ChatsMessageOutput
	edit  *api.ChatsMessageOutput
}

// sentMsg is a text sent, or the error it met.
type sentMsg struct {
	place  place
	text   string
	status string
	err    error
}

// editedMsg is the text back from the user's editor.
type editedMsg struct {
	text string
	err  error
}

// cycle is the members Tab goes through for the name being typed, after
// start; at is the one in the text, -1 while they are read.
type cycle struct {
	start, word string
	members     []refs.Member
	at          int
}

// membersMsg is the members of a cycle, read.
type membersMsg struct {
	cycle   *cycle
	members []refs.Member
	err     error
}

func newComposer(theme tui.Theme, newline key.Binding) textarea.Model {
	c := textarea.New()
	c.Prompt = ""
	c.ShowLineNumbers = false
	c.CharLimit = 0
	c.DynamicHeight = true
	c.MinHeight, c.MaxHeight = 1, composerRows
	// Lines past the ones shown scroll.
	c.MaxContentHeight = 10000
	styles := textarea.DefaultStyles(theme.Dark)
	styles.Focused.CursorLine = lipgloss.NewStyle()
	styles.Cursor.Blink = false // The view is only drawn when it changes.
	c.SetStyles(styles)
	c.KeyMap.InsertNewline = newline
	c.Focus()
	return c
}

// here is where the text on the screen is written.
func (v *View) here() place {
	if v.room == nil {
		return place{}
	}
	return place{chat: v.room.chat.Id, root: v.room.root}
}

// keep keeps the text being written for when its room opens again.
func (v *View) keep() {
	if v.room == nil {
		return
	}
	v.draft.text = v.composer.Value()
	if v.draft == (draft{}) {
		delete(v.drafts, v.here())
		return
	}
	v.drafts[v.here()] = v.draft
}

// restore puts the text left in the room back.
func (v *View) restore() {
	v.draft = v.drafts[v.here()]
	v.write(v.draft.text)
}

// write replaces the text, the cursor at its end.
func (v *View) write(text string) {
	v.cycle = nil
	v.composer.SetValue(text)
}

func (v *View) textKey(msg tea.KeyPressMsg) tea.Cmd {
	if v.onlySends() {
		return v.noticeKey(msg)
	}
	k := v.keys
	if key.Matches(msg, k.Tab) {
		return v.tab()
	}
	v.cycle = nil
	switch {
	case key.Matches(msg, k.Newline):
	case key.Matches(msg, k.Send):
		return v.send()
	case key.Matches(msg, k.Cancel):
		switch {
		case v.draft.edit != nil:
			v.draft = draft{}
			v.write("")
			return nil
		case v.draft.reply != nil:
			v.draft.reply = nil
			return nil
		}
		return v.turnToMessages()
	case key.Matches(msg, k.Prev), msg.String() == "up" && v.composer.Value() == "":
		return v.turnToMessages()
	case key.Matches(msg, k.Editor):
		return v.inEditor()
	case key.Matches(msg, k.Attach):
		return v.attach()
	case key.Matches(msg, k.Poll):
		return v.newPoll()
	}
	return v.typed(msg)
}

// send posts the text, or changes the message it is of. It stays on the
// screen until the server took it.
func (v *View) send() tea.Cmd {
	text := v.composer.Value()
	if strings.TrimSpace(text) == "" || v.sending || v.room == nil {
		return nil
	}
	v.sending = true
	return v.post(text, nil, nil)
}

// post sends text with the files at paths, or as the question of poll.
func (v *View) post(text string, paths []string, poll *conversation.Poll) tea.Cmd {
	loc, at, d, names := v.env.Locale, v.here(), v.draft, maps.Clone(v.names)
	chat := v.room.chat
	return func() tea.Msg {
		sent := sentMsg{place: at, text: text}
		body, nobody, err := v.calls.Named(v.ctx, mentioning(strings.TrimSpace(text), names))
		if err != nil {
			sent.err = err
			return sent
		}
		if len(nobody) > 0 {
			sent.status = loc.Get("%s mentions nobody: left as text", strings.Join(nobody, ", "))
		}
		if d.edit != nil {
			_, sent.err = v.calls.Edit(v.ctx, &chat, d.edit.Id, body)
			return sent
		}
		in := api.ChatsPostMessageInput{Body: body}
		if at.root != uuid.Nil {
			in.ThreadRoot = &at.root
		}
		if d.reply != nil {
			in.ReplyTo = &d.reply.Id
		}
		if poll != nil {
			poll.Set(&in)
		}
		_, sent.err = v.calls.Post(v.ctx, &chat, in, paths)
		return sent
	}
}

func (v *View) sent(msg sentMsg) tea.Cmd {
	v.sending = false
	if errors.Is(msg.err, tui.ErrAborted) {
		return nil
	}
	v.say(msg.status, msg.err)
	if msg.err != nil {
		return nil
	}
	if msg.place != v.here() {
		if v.drafts[msg.place].text == msg.text {
			delete(v.drafts, msg.place)
		}
		return v.refresh()
	}
	if v.draft.edit == nil {
		v.follow = true
		v.room.seen = v.room.chat.LastSeq
	}
	v.draft = draft{}
	// What was typed since stays.
	if v.composer.Value() == msg.text {
		v.write("")
	}
	return v.refresh()
}

// startEdit puts the text of a message of the user's to be changed.
func (v *View) startEdit(m *api.ChatsMessageOutput) tea.Cmd {
	body := deref(m.Body)
	for _, id := range refs.MentionedIDs(body) {
		if name := v.text.Names[id]; name != "" {
			v.names[name] = id
			body = strings.ReplaceAll(body, "<@"+id.String()+">", quoted(name))
		}
	}
	kept := *m
	v.draft = draft{edit: &kept}
	v.write(body)
	return v.turn(onText)
}

// inEditor opens the text in the user's editor.
func (v *View) inEditor() tea.Cmd {
	text := v.composer.Value()
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, _ tui.Env) error {
		var err error
		text, err = richtext.Edit(ctx, v.calls.St, text)
		return err
	}, func(err error) tea.Msg { return editedMsg{text: text, err: err} })
}

func (v *View) edited(msg editedMsg) {
	if msg.err != nil {
		v.say("", msg.err)
		return
	}
	v.write(strings.TrimRight(msg.text, "\n"))
}

// attach asks for a file, then sends it with the text.
func (v *View) attach() tea.Cmd {
	if v.sending || v.room == nil {
		return nil
	}
	loc := v.env.Locale
	if v.draft.edit != nil {
		v.say("", loc.Errorf("a file goes with a new message: Esc leaves the one being changed"))
		return nil
	}
	v.sending = true
	text := v.composer.Value()
	at := v.here()
	var sent sentMsg
	return tui.Exec(v.ctx, v.env, func(ctx context.Context, env tui.Env) error {
		path := ""
		err := tui.Form(ctx, env, []tui.FormField{{
			Title: loc.Get("File to send with the message"), Value: &path, Required: true, Path: true,
		}})
		if err != nil {
			return err
		}
		sent, _ = v.post(text, []string{path}, nil)().(sentMsg)
		return sent.err
	}, func(err error) tea.Msg {
		sent.err = err
		sent.place, sent.text = at, text
		return sent
	})
}

// naming finds the member's name being typed at the end of a text.
var naming = regexp.MustCompile(`(?:^|\s)@"?([^\s"@]+)$`)

// tab completes the member's name being typed, then goes from one to the
// next; without one, it goes to the list of chats.
func (v *View) tab() tea.Cmd {
	if c := v.cycle; c != nil {
		if len(c.members) > 0 {
			c.at = (c.at + 1) % len(c.members)
			v.name(c)
		}
		return nil
	}
	text := v.composer.Value()
	at := naming.FindStringSubmatchIndex(text)
	if at == nil || v.composer.Line() != v.composer.LineCount()-1 {
		return v.turn(onChats)
	}
	word := text[at[2]:at[3]]
	c := &cycle{start: text[:strings.LastIndexByte(text, '@')], word: word, at: -1}
	v.cycle = c
	return func() tea.Msg {
		members, err := v.calls.R.MembersNamed(v.ctx, word)
		return membersMsg{cycle: c, members: members, err: err}
	}
}

func (v *View) gotMembers(msg membersMsg) {
	if v.cycle != msg.cycle {
		return // The user typed on.
	}
	if msg.err != nil || len(msg.members) == 0 {
		v.cycle = nil
		if msg.err == nil {
			msg.err = v.env.Locale.Errorf("no member's name starts with %s", msg.cycle.word)
		}
		v.say("", msg.err)
		return
	}
	v.cycle.members, v.cycle.at = msg.members, 0
	v.name(v.cycle)
}

// name writes the member of c in the text.
func (v *View) name(c *cycle) {
	m := c.members[c.at]
	v.names[m.Name] = m.ID
	v.composer.SetValue(c.start + quoted(m.Name) + " ")
}

// quoted is the mention of a name, as the user types it.
func quoted(name string) string {
	return refs.PrefixPerson + `"` + name + `"`
}

// mentioning is text with the members of names as the server reads
// mentions.
func mentioning(text string, names map[string]uuid.UUID) string {
	for name, id := range names {
		text = strings.ReplaceAll(text, quoted(name), "<@"+id.String()+">")
	}
	return text
}
