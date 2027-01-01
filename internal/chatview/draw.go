package chatview

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/output"
	"busypeople.tech/cli/internal/private"
	"busypeople.tech/cli/internal/refs"
	"busypeople.tech/cli/internal/tui"
)

// The sizes of the view, in cells.
const (
	// headerRows are the lines over the messages.
	headerRows = 1
	// listWidth is the width of the list of chats, beside the messages
	// from wideEnough on; on narrower screens, each has the whole width in
	// turn.
	listWidth  = 28
	wideEnough = 76
	// maxText is the widest messages are wrapped, to stay readable.
	maxText = 110
)

// piece is the text of a message, rendered.
type piece struct {
	// key is what it was rendered from.
	key      string
	lines    []string
	pictures []tui.Picture
}

// pieceMsg is messages rendered, by id.
type pieceMsg map[uuid.UUID]piece

// page is the messages of the room laid out: its lines, the pictures over
// them, and the first line of each message.
type page struct {
	lines    []string
	pictures []tui.Picture
	starts   []start
}

// start is where a message starts, and the line after its last.
type start struct {
	id        uuid.UUID
	from, end int
}

// resize gives the text being written its width, which its height comes
// from.
func (v *View) resize() {
	if w := v.mainWidth(); w > 0 {
		v.composer.SetWidth(w - 1)
	}
	v.emoji.SetWidth(max(v.width/3, 10))
	v.filter.SetWidth(listWidth - 4)
}

// left is the column the messages start at.
func (v *View) left() int {
	if v.width >= wideEnough {
		return listWidth + 1
	}
	return 0
}

// mainWidth is the width of the messages, 0 when the list hides them.
func (v *View) mainWidth() int {
	if v.width < wideEnough && v.focus == onChats {
		return 0
	}
	return v.width - v.left()
}

// pageRows is how many lines of messages show.
func (v *View) pageRows() int {
	// The line over the text, the text, the help line.
	rows := v.composer.Height()
	if v.onlySends() {
		rows = len(v.written())
	}
	return max(v.height-headerRows-1-rows-1, 1)
}

// textWidth is the width messages are rendered at, beside the bar of the
// one selected.
func (v *View) textWidth() int {
	return min(max(v.mainWidth()-1, 10), maxText)
}

// render renders the messages of the room that changed, or whose width
// did: their text first, then again with their pictures.
func (v *View) render() tea.Cmd {
	if v.room == nil || v.mainWidth() == 0 {
		return nil
	}
	type job struct {
		id       uuid.UUID
		key      string
		markdown string
	}
	width := v.textWidth()
	for i := range v.room.list {
		v.text.Numbers[v.room.list[i].Id] = v.room.list[i].Seq
	}
	v.hint()
	var jobs, drawn []job
	for i := range v.room.list {
		m := &v.room.list[i]
		markdown := v.markdown(m)
		k := strconv.Itoa(width) + "\n" + markdown
		if v.asked[m.Id] == k {
			continue
		}
		v.asked[m.Id] = k
		j := job{id: m.Id, key: k, markdown: markdown}
		jobs = append(jobs, j)
		if v.env.Images != tea.ImageProtocolAuto && strings.Contains(markdown, "]("+refs.ShortFilePrefix) {
			drawn = append(drawn, j)
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	printer, r := v.calls.St.Printer, v.calls.R
	cmds := []tea.Cmd{func() tea.Msg {
		msg := pieceMsg{}
		for _, j := range jobs {
			lines, _, err := printer.Piece(v.ctx, j.markdown, width, []string{refs.ShortFilePrefix}, nil)
			if err != nil {
				lines = strings.Split(ansi.Wrap(output.Undim(j.markdown), width, ""), "\n")
			}
			msg[j.id] = piece{key: j.key, lines: lines}
		}
		return msg
	}}
	for _, j := range drawn {
		cmds = append(cmds, func() tea.Msg {
			lines, pictures, err := printer.Piece(v.ctx, j.markdown, width, []string{refs.ShortFilePrefix}, r.Picture)
			if err != nil || len(pictures) == 0 {
				return nil
			}
			return pieceMsg{j.id: {key: j.key, lines: lines, pictures: pictures}}
		})
	}
	return tea.Batch(cmds...)
}

// markdown is the text of m under its title, in Markdown.
func (v *View) markdown(m *api.ChatsMessageOutput) string {
	markdown := strings.Join(v.text.Blocks(m), "\n\n")
	if v.dimmed(m) {
		return output.DimBlock(markdown)
	}
	return markdown
}

// hint has the message selected say how to use its buttons.
func (v *View) hint() {
	v.text.Hinted = uuid.Nil
	if v.focus == onMessages {
		v.text.Hinted = v.room.selected
	}
}

func (v *View) gotPieces(msg pieceMsg) {
	for id, p := range msg {
		// The text alone may come after the pictures.
		if now := v.pieces[id]; v.asked[id] == p.key && (now.key != p.key || len(now.pictures) == 0) {
			v.pieces[id] = p
		}
	}
}

// layout lays the messages out again, what was on the first line kept
// there, or the latest in sight when they are followed.
func (v *View) layout() {
	if v.room == nil || v.mainWidth() == 0 {
		return
	}
	var top uuid.UUID
	under := 0
	for _, s := range v.page.starts {
		if s.end > v.offset {
			top, under = s.id, v.offset-s.from
			break
		}
	}
	v.page = v.lay()
	last := max(len(v.page.lines)-v.pageRows(), 0)
	if i := slices.IndexFunc(v.page.starts, func(s start) bool { return s.id == top }); i >= 0 {
		v.offset = v.page.starts[i].from + under
	}
	if v.follow {
		v.offset = last
	}
	v.offset = min(max(v.offset, 0), last)
	// A message selected that grew, or was just written, stays in sight.
	if v.focus == onMessages {
		v.inSight()
	}
}

// lay lays the messages of the room out.
func (v *View) lay() page {
	loc, faint := v.env.Locale, v.env.Theme.Faint()
	var p page
	width := v.textWidth()
	day, fresh := "", false
	for i := range v.room.list {
		m := &v.room.list[i]
		if d := i18n.Date(loc, local(m.CreatedAt)); d != day {
			day = d
			p.lines = append(p.lines, faint.Render(rule(" "+d+" ", width)), "")
		}
		if !fresh && m.Seq > v.room.seen && deref(m.Author) != v.me && m.Id != v.room.root {
			fresh = true
			p.lines = append(p.lines, v.env.Theme.Info().Render(rule(" "+loc.Get("new")+" ", width)), "")
		}
		bar := " "
		if v.focus == onMessages && m.Id == v.room.selected {
			bar = v.env.Theme.Heading().Render("▌")
		}
		from := len(p.lines)
		p.lines = append(p.lines, bar+v.title(m, width))
		body, ok := v.pieces[m.Id]
		if !ok {
			body.lines = v.unrendered(m, width)
		}
		for _, pic := range body.pictures {
			pic.Row += len(p.lines)
			pic.Col++
			p.pictures = append(p.pictures, pic)
		}
		for _, line := range body.lines {
			p.lines = append(p.lines, bar+line)
		}
		p.starts = append(p.starts, start{id: m.Id, from: from, end: len(p.lines)})
		p.lines = append(p.lines, "")
	}
	if len(v.room.list) == 0 && v.room.loaded {
		p.lines = append(p.lines, faint.Render("  "+loc.Get("No message.")))
	}
	return p
}

// dimmed tells whether m is drawn dimmed: never the message selected, which
// stays easy to read.
func (v *View) dimmed(m *api.ChatsMessageOutput) bool {
	return v.text.Dimmed(m) && (v.focus != onMessages || m.Id != v.room.selected)
}

// title is the first line of a message: who, when, its number.
func (v *View) title(m *api.ChatsMessageOutput, width int) string {
	faint := append(
		[]string{i18n.Clock(v.env.Locale, local(m.CreatedAt)), strconv.FormatInt(m.Seq, 10)},
		v.text.Marks(m)...)
	text := v.env.Theme.Faint().Render(strings.Join(faint, " · "))
	if author := v.text.Author(m); author != "" {
		text = v.env.Theme.Heading().Render(oneLine(author)) + "  " + text
	}
	return v.toned(m, ansi.Truncate(" "+text, width, "…"))[0]
}

// unrendered are the lines of m until its text is rendered.
func (v *View) unrendered(m *api.ChatsMessageOutput, width int) []string {
	return v.toned(m, strings.Split(ansi.Wrap("  "+v.text.Line(m, 1000), width, ""), "\n")...)
}

// toned are lines of m, dimmed when it is.
func (v *View) toned(m *api.ChatsMessageOutput, lines ...string) []string {
	if v.dimmed(m) {
		for i := range lines {
			lines[i] = v.calls.St.Printer.DimLine(lines[i])
		}
	}
	return lines
}

// scroll moves the messages by rows, and reads older ones past the first.
func (v *View) scroll(rows int) tea.Cmd {
	last := max(len(v.page.lines)-v.pageRows(), 0)
	v.offset = min(max(v.offset+rows, 0), last)
	v.follow = v.offset == last
	if v.focus == onMessages {
		// The selection follows, or it would pull the messages back.
		for _, s := range v.page.starts {
			if s.from >= v.offset || s.end >= v.offset+v.pageRows() {
				v.room.selected = s.id
				break
			}
		}
	}
	if v.offset == 0 && rows < 0 {
		return v.loadOlder()
	}
	return nil
}

// reveal scrolls to the message selected.
func (v *View) reveal() {
	list := v.room.list
	v.follow = len(list) > 0 && list[len(list)-1].Id == v.room.selected
	v.inSight()
}

// inSight scrolls as little as shows the message selected, its first line
// when it is taller than the screen.
func (v *View) inSight() {
	i := slices.IndexFunc(v.page.starts, func(s start) bool { return s.id == v.room.selected })
	if i < 0 || v.follow {
		return
	}
	s, rows := v.page.starts[i], v.pageRows()
	if s.end-s.from > rows && v.offset > s.from && v.offset < s.end {
		return // Being read.
	}
	v.offset = min(max(v.offset, s.end-rows), s.from)
}

// draw draws the whole screen.
func (v *View) draw() string {
	main, body := v.mainWidth(), v.height-1
	var rows []string
	if main > 0 {
		rows = v.drawRoom(main, body)
	}
	if left := v.left(); left > 0 || main == 0 {
		width := listWidth
		if main == 0 {
			width = v.width
		}
		list := v.drawChats(width, body)
		if main == 0 {
			rows = list
		} else {
			line := v.env.Theme.Faint().Render("│")
			for i := range rows {
				rows[i] = list[i] + line + rows[i]
			}
		}
	}
	return strings.Join(append(rows, v.footer()), "\n")
}

// drawRoom draws the room, height lines of width cells.
func (v *View) drawRoom(width, height int) []string {
	rows := make([]string, 0, height)
	rows = append(rows, fit(v.header(), width))
	for i := range v.pageRows() {
		line := ""
		if at := v.offset + i; at < len(v.page.lines) {
			line = v.page.lines[at]
		}
		rows = append(rows, fit(line, width))
	}
	rows = append(rows, fit(v.over(width), width))
	for _, line := range v.written() {
		rows = append(rows, fit(" "+line, width))
	}
	for len(rows) < height {
		rows = append(rows, fit("", width))
	}
	return rows[:height]
}

// header names the room.
func (v *View) header() string {
	loc := v.env.Locale
	r := v.room
	if r == nil {
		return " " + v.env.Theme.Faint().Render(loc.Get("Loading..."))
	}
	name := r.label
	if r.root != uuid.Nil {
		name = loc.Get("Thread of %d in %s", v.text.Numbers[r.root], r.label)
	}
	text := " " + v.env.Theme.Heading().Render(oneLine(name))
	text += v.presenceOf(r.chat.Peer)
	switch about := oneLine(deref(r.chat.Description)); {
	case private.Is(&r.chat) && r.locked != "":
		text += v.env.Theme.Bad().Render("  " + loc.Get("encrypted, closed here"))
	case private.Is(&r.chat):
		text += v.env.Theme.Faint().Render("  " + loc.Get("end-to-end encrypted"))
	case about != "" && r.root == uuid.Nil:
		text += v.env.Theme.Faint().Render("  " + about)
	}
	return text
}

// over is the line over the text: the question asked, the emoji typed, the
// names Tab goes through, what the text is about.
func (v *View) over(width int) string {
	loc, theme := v.env.Locale, v.env.Theme
	switch {
	case v.ask != nil:
		return " " + theme.Bad().Render(v.ask.text)
	case v.reacting:
		choices := make([]string, len(quick))
		for i, emoji := range quick {
			choices[i] = strconv.Itoa(i+1) + " " + emoji
		}
		return " " + v.emoji.View() + " " + theme.Faint().Render(strings.Join(choices, "  "))
	case v.ballot != nil:
		return v.balloting()
	case v.pressing != nil:
		return v.pressable()
	case v.opening != nil:
		return v.places()
	case v.cycle != nil && len(v.cycle.members) > 1:
		names := make([]string, len(v.cycle.members))
		for i, m := range v.cycle.members {
			names[i] = theme.Faint().Render(m.Name)
			if i == v.cycle.at {
				names[i] = theme.Heading().Render(m.Name)
			}
		}
		return " " + strings.Join(names[max(v.cycle.at-2, 0):], "  ")
	}
	text := ""
	switch {
	case v.sending:
		text = loc.Get("Sending...")
	case v.draft.edit != nil:
		text = loc.Get("Changing %d", v.draft.edit.Seq)
	case v.draft.reply != nil:
		text = loc.Get("Answering %s", v.line(v.draft.reply))
	case v.offset+v.pageRows() < len(v.page.lines):
		text = loc.Get("↓ more below")
	}
	if text != "" {
		text = " " + text + " "
	}
	style := theme.Faint()
	if v.focus == onText {
		style = theme.Info()
	}
	return style.Render(rule(ansi.Truncate(text, max(width-4, 0), "…"), width))
}

// drawChats draws the list of chats, height lines of width cells.
func (v *View) drawChats(width, height int) []string {
	loc, theme := v.env.Locale, v.env.Theme
	title := " " + theme.Heading().Render(loc.Get("Chats"))
	if v.filtering || v.filter.Value() != "" {
		title = " " + v.filter.View()
	}
	rows := []string{fit(title, width)}
	list := v.listed()
	cursor, shown := v.cursor(list), height-1
	first := max(cursor-shown+1, 0)
	for i := first; i < len(list) && i < first+shown; i++ {
		rows = append(rows, v.row(list[i], i == cursor, width))
	}
	if len(list) == 0 && !v.listing {
		rows = append(rows, fit(" "+theme.Faint().Render(loc.Get("No chat.")), width))
	}
	for len(rows) < height {
		rows = append(rows, fit("", width))
	}
	return rows[:height]
}

// row is a chat in the list: its name, and what is not read there.
func (v *View) row(e entry, cursor bool, width int) string {
	theme := v.env.Theme
	mark := " "
	if cursor && (v.focus == onChats || v.filtering) {
		mark = theme.Heading().Render("▌")
	}
	count := ""
	switch {
	case e.unread.Mentions > 0:
		count = "@" + strconv.FormatInt(e.unread.Mentions, 10)
	case e.unread.Unread > 0:
		count = strconv.FormatInt(e.unread.Unread, 10)
	case e.unread.Threads > 0:
		count = "↳" + strconv.FormatInt(e.unread.Threads, 10)
	}
	dot := v.dot(e.chat.Peer)
	taken := lipgloss.Width(count) + lipgloss.Width(dot)
	name := ansi.Truncate(oneLine(e.label), max(width-taken-3, 1), "…")
	gap := strings.Repeat(" ", max(width-2-lipgloss.Width(name)-taken, 0))
	style := lipgloss.NewStyle()
	switch {
	case v.room != nil && e.chat.Id == v.room.chat.Id:
		style = theme.Heading()
	case count != "":
		style = style.Bold(true)
	case e.chat.Membership != nil && e.chat.Membership.Muted:
		style = theme.Faint()
	}
	return mark + style.Render(name) + dot + gap + theme.Info().Render(count) + " "
}

// footer is what was just done, else the keys.
func (v *View) footer() string {
	if v.status.Text != "" {
		style := v.env.Theme.Info()
		switch v.status.Level {
		case tui.StatusGood:
			style = v.env.Theme.Good()
		case tui.StatusBad:
			style = v.env.Theme.Bad()
		case tui.StatusInfo:
		}
		return fit(" "+style.Render(oneLine(v.status.Text)), v.width)
	}
	return fit(" "+v.help.ShortHelpView(v.shown()), v.width)
}

// fit is a line cut or filled to width cells.
func fit(line string, width int) string {
	line = ansi.Truncate(line, width, "…")
	return line + strings.Repeat(" ", max(width-lipgloss.Width(line), 0))
}

// rule is a line across width cells, with text near its start.
func rule(text string, width int) string {
	const before = 2
	return strings.Repeat("─", before) + text + strings.Repeat("─", max(width-before-lipgloss.Width(text), 0))
}

func local(t time.Time) time.Time {
	return t.Local() //nolint:gosmopolitan // Shown to the user, in their time.
}
