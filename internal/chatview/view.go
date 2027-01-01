// Package chatview is bp's full-screen chat client: the user's chats on
// the left, the messages of the one open on the right, a thread in their
// place when one is opened, and the text being written under them.
package chatview

import (
	"context"
	"image"
	"maps"
	"slices"
	"strings"

	"busypeople.tech/server/pkg/api"
	"busypeople.tech/server/pkg/realtime"
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/conversation"
	"busypeople.tech/cli/internal/live"
	"busypeople.tech/cli/internal/tui"
)

// Options are what the view opens on.
type Options struct {
	// Chat is the chat opened first; the most recently active one when nil.
	Chat *api.ChatsChatOutput
	// Watch follows the chats as they change; without it, the view only
	// reads them again after what the user does.
	Watch bool
}

// View is the chat client. Three parts take the keys in turn: the list of
// chats, the messages, one of them selected, and the text being written.
type View struct {
	ctx   context.Context //nolint:containedctx // The view's commands call the API.
	env   tui.Env
	calls conversation.Client
	opts  Options
	me    uuid.UUID
	keys  keys
	help  help.Model
	text  *conversation.Text

	focus  focus
	width  int
	height int
	// away is that the terminal lost the focus: nothing is marked read.
	away bool

	chats     []entry
	chat      uuid.UUID // The one the cursor of the list is on.
	listing   bool
	listAgain bool
	// regrouping is that the encryption of the chats is being followed.
	regrouping bool
	filter     textinput.Model
	filtering  bool

	room   *room
	pieces map[uuid.UUID]piece
	asked  map[uuid.UUID]string
	page   page
	offset int
	// follow keeps the latest message in sight.
	follow bool

	composer textarea.Model
	drafts   map[place]draft
	draft    draft
	names    map[string]uuid.UUID // The members the text mentions, by name.
	cycle    *cycle
	sending  bool
	emoji    textinput.Model
	reacting bool
	ballot   *ballot
	// pressing is the message whose button to use is asked.
	pressing *api.ChatsMessageOutput
	// opening is the button for which where to open is asked.
	opening *opening
	ask     *question

	status tui.StatusMsg
	change chan struct{}

	// there is the presence of the people of the direct chats, by id, and
	// moves its changes.
	there map[uuid.UUID]api.RealtimePresenceOutputStatus
	moves chan presenceMsg
}

// New returns the view, on the chats calls reads.
func New(ctx context.Context, env tui.Env, calls conversation.Client, opts Options) *View {
	loc := env.Locale
	calls.St.Printer.KeepBreaks()
	v := &View{
		ctx: ctx, env: env, calls: calls, opts: opts, keys: newKeys(loc), help: help.New(),
		text: conversation.NewText(loc), width: env.Width, height: env.Height,
		pieces: map[uuid.UUID]piece{}, asked: map[uuid.UUID]string{}, drafts: map[place]draft{},
		names: map[string]uuid.UUID{}, change: make(chan struct{}, 1), follow: true,
		moves: make(chan presenceMsg, moved),
	}
	v.text.Bot = calls.R.Bot
	v.text.Hint = loc.Get("press a to use a button")
	v.me, _ = uuid.Parse(calls.WS.UserID)
	v.help.Styles.ShortKey = env.Theme.Heading()
	v.help.Styles.ShortDesc = env.Theme.Faint()
	v.help.Styles.ShortSeparator = env.Theme.Faint()
	v.filter, v.emoji = textinput.New(), textinput.New()
	for _, input := range []*textinput.Model{&v.filter, &v.emoji} {
		styles := input.Styles()
		styles.Cursor.Blink = false
		input.SetStyles(styles)
	}
	v.filter.Prompt = "/"
	v.emoji.Prompt = loc.Get("Emoji:") + " "
	v.composer = newComposer(env.Theme, v.keys.Newline)
	return v
}

// Init reads the chats and opens the first, then follows them.
func (v *View) Init() tea.Cmd {
	cmds := []tea.Cmd{v.loadChats()}
	if v.opts.Chat != nil {
		cmds = append(cmds, v.enter(entry{chat: *v.opts.Chat, label: v.label(v.opts.Chat)}))
	}
	if v.opts.Watch {
		cmds = append(cmds, v.watch(), v.changed(), v.moving())
	}
	return tea.Batch(cmds...)
}

// Update handles the keys, and what the API answers.
func (v *View) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := v.update(msg)
	if v.width <= 0 || v.height <= 0 {
		return v, cmd
	}
	v.resize()
	cmd = tea.Batch(cmd, v.render())
	v.layout()
	return v, tea.Batch(cmd, v.markRead())
}

// View draws the chats, the messages, the text being written and the help
// line, on the whole screen.
func (v *View) View() tea.View {
	if v.width <= 0 || v.height <= 0 {
		return tea.NewView("")
	}
	out := tea.NewView(v.draw())
	out.AltScreen = true
	out.ReportFocus = true
	if left := v.left(); v.mainWidth() > 0 {
		clip := image.Rect(left, headerRows, v.width, headerRows+v.pageRows())
		for _, pic := range v.page.pictures {
			x, y := left+pic.Col, headerRows+pic.Row-v.offset
			if image.Rect(x, y, x+pic.Cols, y+pic.Rows).Overlaps(clip) {
				out.Images = append(out.Images, tea.Image{
					Image: pic.Image, X: x, Y: y, Width: pic.Cols, Height: pic.Rows, Clip: &clip,
				})
			}
		}
	}
	return out
}

// focus is the part of the view that takes the keys.
type focus int

const (
	onText focus = iota
	onMessages
	onChats
)

// question is what the view asks before doing something; y does it.
type question struct {
	text string
	do   func() tea.Cmd
}

// doneMsg is what an action did.
type doneMsg struct {
	status string
	err    error
}

// changedMsg says that something changed in the chats.
type changedMsg struct{}

func (v *View) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		v.width, v.height = msg.Width, msg.Height
	case tea.FocusMsg:
		v.away = false
	case tea.BlurMsg:
		v.away = true
	case tea.KeyPressMsg:
		return v.key(msg)
	case tea.PasteMsg:
		return v.typed(msg)
	case chatsMsg:
		return v.gotChats(msg)
	case roomMsg:
		return v.gotRoom(msg)
	case pieceMsg:
		v.gotPieces(msg)
	case sentMsg:
		return v.sent(msg)
	case membersMsg:
		v.gotMembers(msg)
	case editedMsg:
		v.edited(msg)
	case tui.StatusMsg:
		v.status = msg
	case filledMsg:
		return v.filled(msg)
	case doneMsg:
		v.say(msg.status, msg.err)
		return v.refresh()
	case foundMsg:
		return v.found(msg)
	case regroupedMsg:
		v.regrouping = false
	case readMsg:
		return v.loadChats()
	case presenceMsg:
		return v.gotPresence(msg)
	case changedMsg:
		return tea.Batch(v.refresh(), v.changed())
	default:
		return v.typed(msg) // The cursor's blinks.
	}
	return nil
}

// key hands a key to what waits for one, else to the part in focus.
func (v *View) key(msg tea.KeyPressMsg) tea.Cmd {
	v.status = tui.StatusMsg{}
	if key.Matches(msg, v.keys.Exit) {
		return tea.Quit
	}
	switch {
	case v.ask != nil:
		do := v.ask.do
		v.ask = nil
		if key.Matches(msg, v.keys.Yes) {
			return do()
		}
		return nil
	case v.reacting:
		return v.emojiKey(msg)
	case v.ballot != nil:
		return v.ballotKey(msg)
	case v.pressing != nil:
		return v.pressKey(msg)
	case v.opening != nil:
		return v.openKey(msg)
	case v.filtering:
		return v.filterKey(msg)
	case key.Matches(msg, v.keys.PageUp):
		return v.scroll(1 - v.pageRows())
	case key.Matches(msg, v.keys.PageDown):
		return v.scroll(v.pageRows() - 1)
	case key.Matches(msg, v.keys.PrevChat):
		return v.neighbor(-1)
	case key.Matches(msg, v.keys.NextChat):
		return v.neighbor(1)
	}
	switch v.focus {
	case onChats:
		return v.chatsKey(msg)
	case onMessages:
		return v.messagesKey(msg)
	case onText:
	}
	return v.textKey(msg)
}

// typed hands msg to the text in focus.
func (v *View) typed(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch {
	case v.reacting:
		v.emoji, cmd = v.emoji.Update(msg)
	case v.filtering:
		v.filter, cmd = v.filter.Update(msg)
	case v.onlySends():
		// Nothing is written there.
	default:
		v.composer, cmd = v.composer.Update(msg)
	}
	return cmd
}

// turn gives the keys to a part of the view.
func (v *View) turn(to focus) tea.Cmd {
	v.focus = to
	if to == onText {
		if v.room != nil {
			v.room.selected = uuid.Nil
		}
		return v.composer.Focus()
	}
	v.composer.Blur()
	return nil
}

// say shows what an action did, or its error, until the next key.
func (v *View) say(status string, err error) {
	if err != nil {
		v.status = tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		return
	}
	v.status = tui.StatusMsg{Text: status, Level: tui.StatusGood}
}

// act runs do, says what it did, then reads the chats again.
func (v *View) act(do func(ctx context.Context) (string, error)) tea.Cmd {
	return func() tea.Msg {
		status, err := do(v.ctx)
		return doneMsg{status: status, err: err}
	}
}

// refresh reads the chats and the messages shown again.
func (v *View) refresh() tea.Cmd {
	return tea.Batch(v.loadChats(), v.load())
}

// watch follows the chats of the workspace until the view ends: each
// change, of any of them, makes a changedMsg.
func (v *View) watch() tea.Cmd {
	w := live.Watcher{
		APIURL: v.calls.WS.APIURL, Client: v.calls.R.Client(), HTTP: v.calls.St.HTTP,
		Match: func(f realtime.Frame) bool {
			v.presence(f)
			return f.Type == realtime.FrameChatEvent && f.Workspace == v.calls.R.Workspace().String()
		},
		Read: func(context.Context) error {
			select {
			case v.change <- struct{}{}:
			default: // One is waiting already.
			}
			return nil
		},
	}
	if c := v.opts.Chat; c != nil && c.Membership == nil {
		w.Workspace, w.Chat = v.calls.R.Workspace(), c.Id
	}
	return func() tea.Msg {
		if err := w.Run(v.ctx); err != nil {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return nil
	}
}

// changed waits for the next change.
func (v *View) changed() tea.Cmd {
	return func() tea.Msg {
		select {
		case <-v.change:
			return changedMsg{}
		case <-v.ctx.Done():
			return nil
		}
	}
}

// know adds the names read by a command.
func (v *View) know(names map[uuid.UUID]string) {
	maps.Copy(v.text.Names, names)
}

// people reads the names messages need, in a command: known are those the
// view had when it started.
func (v *View) people(
	ctx context.Context,
	known map[uuid.UUID]string,
	list []api.ChatsMessageOutput,
) map[uuid.UUID]string {
	// Without their names, people show as their ids.
	names, _ := v.calls.R.MemberNames(ctx, known, conversation.People(list...)...)
	return names
}

// oneLine is text on one line.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func indexOf(list []api.ChatsMessageOutput, id uuid.UUID) int {
	return slices.IndexFunc(list, func(m api.ChatsMessageOutput) bool { return m.Id == id })
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
