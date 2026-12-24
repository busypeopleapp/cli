package agenda

import (
	"context"
	"maps"
	"time"

	"busypeople.tech/server/pkg/realtime"
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"

	"busypeople.tech/cli/internal/live"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/when"
)

// every is how often the events are read again without the realtime
// socket.
const every = time.Minute

// Options are what the view opens on.
type Options struct {
	Span Span
	Day  time.Time
	// Watch reads the events again when a calendar changes.
	Watch bool
}

// View is the agenda, full screen: a day or a week as the list of its
// events, a month as a grid. d, w and m change it, n and p (or the arrows)
// go to the next and previous one, Enter shows an event, or the day of a
// month.
type View struct {
	ctx    context.Context // Its reads end with the view.
	env    tui.Env
	client Client
	watch  bool
	keys   keys
	help   help.Model
	width  int
	height int

	span Span
	day  time.Time // The one selected.
	// events are those of the days from and to, read.
	events   []Event
	from, to time.Time
	seq      int
	loading  bool
	row      int // Of the lines of a day or week.
	status   tui.StatusMsg

	// open is the event shown, names those of its people and scroll the
	// lines passed.
	open   *Event
	names  map[uuid.UUID]string
	scroll int

	change chan struct{}
}

// New returns the view, which reads its events once run.
func New(ctx context.Context, env tui.Env, client Client, opts Options) *View {
	v := &View{
		ctx: ctx, env: env, client: client, watch: opts.Watch, keys: newKeys(env.Locale), help: help.New(),
		width: env.Width, height: env.Height, span: opts.Span, day: when.Day(opts.Day),
		names: map[uuid.UUID]string{}, change: make(chan struct{}, 1),
	}
	v.help.Styles.ShortKey = env.Theme.Heading()
	v.help.Styles.ShortDesc = env.Theme.Faint()
	v.help.Styles.ShortSeparator = env.Theme.Faint()
	return v
}

// Init reads the events, and follows their changes.
func (v *View) Init() tea.Cmd {
	if !v.watch {
		return v.load()
	}
	return tea.Batch(v.load(), v.follow(), v.changed())
}

// Update handles keys, resizes and what was read.
func (v *View) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		v.width, v.height = msg.Width, msg.Height
	case loadedMsg:
		v.loaded(msg)
	case changedMsg:
		return v, tea.Batch(v.load(), v.changed())
	case namesMsg:
		maps.Copy(v.names, msg)
	case tui.StatusMsg:
		v.status = msg
	case tea.KeyPressMsg:
		v.status = tui.StatusMsg{}
		return v, v.key(msg)
	}
	return v, nil
}

type loadedMsg struct {
	seq      int
	events   []Event
	from, to time.Time
	err      error
}

type changedMsg struct{}

type namesMsg map[uuid.UUID]string

// shown are the days shown: a month's grid has whole weeks.
func (v *View) shown() (time.Time, time.Time) {
	from, to := v.span.Range(v.day)
	if v.span == Month {
		from, _ = Week.Range(from)
		_, to = Week.Range(to.AddDate(0, 0, -1))
	}
	return from, to
}

func (v *View) load() tea.Cmd {
	v.seq++
	v.loading = true
	seq := v.seq
	from, to := v.shown()
	return func() tea.Msg {
		events, err := v.client.Events(v.ctx, from, to)
		return loadedMsg{seq: seq, events: events, from: from, to: to, err: err}
	}
}

func (v *View) loaded(msg loadedMsg) {
	if msg.seq != v.seq {
		return // Another reading is on its way.
	}
	v.loading = false
	if msg.err != nil {
		v.status = tui.StatusMsg{Text: msg.err.Error(), Level: tui.StatusBad}
		return
	}
	same := msg.from.Equal(v.from) && msg.to.Equal(v.to)
	before := v.selected()
	v.events, v.from, v.to = msg.events, msg.from, msg.to
	if same && before != nil {
		// Read again: the cursor stays on its event.
		for i, l := range v.lines() {
			if l.event != nil && l.event.Event == before.Event && l.event.Start.Equal(before.Start) &&
				l.day.Equal(v.day) {
				v.row = i
				return
			}
		}
	}
	v.point()
}

// point puts the cursor on the first event of the day selected, or the
// next one.
func (v *View) point() {
	lines := v.lines()
	last := 0
	for i, l := range lines {
		if l.event == nil {
			continue
		}
		last = i
		if !l.day.Before(v.day) {
			break
		}
	}
	v.row = last
}

func (v *View) key(msg tea.KeyPressMsg) tea.Cmd {
	k := v.keys
	switch {
	case key.Matches(msg, k.Exit):
		return tea.Quit
	case v.open != nil:
		return v.openKey(msg)
	case key.Matches(msg, k.Quit):
		return tea.Quit
	case key.Matches(msg, k.Day):
		return v.turn(Day, v.day)
	case key.Matches(msg, k.Week):
		return v.turn(Week, v.day)
	case key.Matches(msg, k.Month):
		return v.turn(Month, v.day)
	case key.Matches(msg, k.Today):
		return v.turn(v.span, when.Day(time.Now()))
	case key.Matches(msg, k.Next):
		return v.turn(v.span, v.span.Move(v.day, 1))
	case key.Matches(msg, k.Prev):
		return v.turn(v.span, v.span.Move(v.day, -1))
	case key.Matches(msg, k.Reload):
		return v.load()
	case v.span == Month:
		return v.monthKey(msg)
	}
	return v.listKey(msg)
}

// monthKey moves the day selected in the grid.
func (v *View) monthKey(msg tea.KeyPressMsg) tea.Cmd {
	k := v.keys
	switch {
	case key.Matches(msg, k.Left):
		return v.turn(Month, v.day.AddDate(0, 0, -1))
	case key.Matches(msg, k.Right):
		return v.turn(Month, v.day.AddDate(0, 0, 1))
	case key.Matches(msg, k.Up):
		return v.turn(Month, v.day.AddDate(0, 0, -weekDays))
	case key.Matches(msg, k.Down):
		return v.turn(Month, v.day.AddDate(0, 0, weekDays))
	case key.Matches(msg, k.Open):
		return v.turn(Day, v.day)
	}
	return nil
}

// listKey moves among the events of a day or week.
func (v *View) listKey(msg tea.KeyPressMsg) tea.Cmd {
	k := v.keys
	switch {
	case key.Matches(msg, k.Left):
		return v.turn(v.span, v.span.Move(v.day, -1))
	case key.Matches(msg, k.Right):
		return v.turn(v.span, v.span.Move(v.day, 1))
	case key.Matches(msg, k.Up):
		v.step(-1)
	case key.Matches(msg, k.Down):
		v.step(1)
	case key.Matches(msg, k.Open):
		return v.show()
	case key.Matches(msg, k.Browse):
		return v.browse(v.selected())
	}
	return nil
}

func (v *View) openKey(msg tea.KeyPressMsg) tea.Cmd {
	k := v.keys
	switch {
	case key.Matches(msg, k.Back):
		v.open = nil
	case key.Matches(msg, k.Up):
		v.scroll = max(v.scroll-1, 0)
	case key.Matches(msg, k.Down):
		v.scroll++ // The drawing stops it at the end.
	case key.Matches(msg, k.Browse):
		return v.browse(v.open)
	}
	return nil
}

// turn shows a span around day; the events are read when others show.
func (v *View) turn(span Span, day time.Time) tea.Cmd {
	from, to := v.shown()
	v.span, v.day = span, when.Day(day)
	if f, t := v.shown(); f.Equal(from) && t.Equal(to) {
		v.point()
		return nil
	}
	return v.load()
}

// step moves the cursor to the next event, or the previous one.
func (v *View) step(by int) {
	lines := v.lines()
	for i := v.row + by; i >= 0 && i < len(lines); i += by {
		if lines[i].event != nil {
			v.row, v.day = i, lines[i].day
			return
		}
	}
}

// selected is the event under the cursor of a day or week, nil without
// one.
func (v *View) selected() *Event {
	if v.span == Month {
		return nil
	}
	if lines := v.lines(); v.row < len(lines) {
		return lines[v.row].event
	}
	return nil
}

// show opens the event selected, and reads the names of its people.
func (v *View) show() tea.Cmd {
	e := v.selected()
	if e == nil {
		return nil
	}
	v.open, v.scroll = e, 0
	var ids []uuid.UUID
	if d := e.Details; d != nil {
		if d.CreatedBy != nil {
			ids = append(ids, *d.CreatedBy)
		}
		if d.Attendees != nil {
			for _, a := range *d.Attendees {
				ids = append(ids, a.User)
			}
		}
	}
	return func() tea.Msg {
		// Without their names, people show as their ids.
		names, _ := v.client.R.MemberNames(v.ctx, nil, ids...)
		return namesMsg(names)
	}
}

func (v *View) browse(e *Event) tea.Cmd {
	if e == nil {
		return nil
	}
	link := v.client.R.EventLink(e.Event, e.Calendar).URL
	loc, open := v.env.Locale, v.client.St.OpenURL
	return func() tea.Msg {
		if open == nil {
			return tui.StatusMsg{Text: link}
		}
		if err := open(link); err != nil {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return tui.StatusMsg{Text: loc.Get("Opened %s", link), Level: tui.StatusGood}
	}
}

// follow says when a calendar of the workspace changed.
func (v *View) follow() tea.Cmd {
	first := true
	w := live.Watcher{
		APIURL: v.client.WS.APIURL, Client: v.client.R.Client(), HTTP: v.client.St.HTTP, Every: every,
		Match: func(f realtime.Frame) bool {
			return f.Type == realtime.FrameCalendarEvent && f.Workspace == v.client.R.Workspace().String()
		},
		Read: func(context.Context) error {
			if first {
				first = false // Init reads them.
				return nil
			}
			select {
			case v.change <- struct{}{}:
			default: // One is waiting already.
			}
			return nil
		},
	}
	return func() tea.Msg {
		if err := w.Run(v.ctx); err != nil {
			return tui.StatusMsg{Text: err.Error(), Level: tui.StatusBad}
		}
		return nil
	}
}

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
