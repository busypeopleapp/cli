package agenda

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"busypeople.tech/server/pkg/api"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"busypeople.tech/cli/internal/i18n"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/when"
)

// The size of the view when the terminal doesn't say, and the lines around
// its middle: the title, and the help or what was just done.
const (
	defaultWidth  = 80
	defaultHeight = 24
	aroundLines   = 3
)

// hourCell is the width from which a day of the grid shows the hours of
// its events.
const hourCell = 16

// line is a line of a day or week: a day's header, or one of its events.
type line struct {
	day   time.Time
	event *Event
}

// View draws the agenda, or the event open.
func (v *View) View() tea.View {
	width, height := v.size()
	rows := max(height-aroundLines, 1)
	title := v.span.Name(v.env.Locale, v.day)
	var middle []string
	switch {
	case v.open != nil:
		title = Title(v.env.Locale, v.open.CalendarsOccurrenceOutput)
		middle = v.details(rows)
	case v.span == Month:
		middle = v.grid(width, rows)
	default:
		middle = v.list(width, rows)
	}
	head := v.env.Theme.Heading().Render(ansi.Truncate(title, width, "…"))
	if v.loading {
		head += v.env.Theme.Faint().Render("  " + v.env.Locale.Get("loading…"))
	}
	lines := make([]string, height)
	lines[0] = head
	copy(lines[min(2, height-1):height-1], middle)
	lines[height-1] = v.footer()
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], width, "…")
	}
	out := tea.NewView(strings.Join(lines, "\n"))
	out.AltScreen = true
	return out
}

func (v *View) size() (int, int) {
	width, height := v.width, v.height
	if width <= 0 {
		width = defaultWidth
	}
	if height <= 0 {
		height = defaultHeight
	}
	return width, height
}

// lines are the lines of a day or week: each day, then its events.
func (v *View) lines() []line {
	from, to := v.shown()
	var lines []line
	for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
		if v.span == Week {
			lines = append(lines, line{day: day})
		}
		for _, e := range v.on(day) {
			lines = append(lines, line{day: day, event: e})
		}
	}
	return lines
}

// on are the events of a day.
func (v *View) on(day time.Time) []*Event {
	var list []*Event
	for i := range v.events {
		if first, last := Days(v.events[i].CalendarsOccurrenceOutput); !day.Before(first) && !day.After(last) {
			list = append(list, &v.events[i])
		}
	}
	return list
}

// list draws a day or week, the event selected in sight.
func (v *View) list(width, rows int) []string {
	loc, theme := v.env.Locale, v.env.Theme
	lines := v.lines()
	if v.span == Day && len(lines) == 0 && !v.loading {
		return []string{theme.Faint().Render(loc.Get("No event."))}
	}
	today := when.Day(time.Now())
	first := max(min(v.row-rows/2, len(lines)-rows), 0)
	drawn := make([]string, 0, rows)
	for i := first; i < min(first+rows, len(lines)); i++ {
		l := lines[i]
		if l.event != nil {
			drawn = append(drawn, v.event(l, i == v.row, width))
			continue
		}
		text := weekday(loc, l.day) + " " + i18n.Day(loc, l.day)
		if l.day.Equal(today) {
			text += " · " + loc.Get("today")
		}
		style := theme.Label()
		if i+1 == len(lines) || lines[i+1].event == nil {
			style = theme.Faint() // Nothing that day.
		}
		drawn = append(drawn, style.Render(text))
	}
	return drawn
}

// event draws an event of a day: its hours, title, place and state.
func (v *View) event(l line, selected bool, width int) string {
	loc, theme, e := v.env.Locale, v.env.Theme, *l.event
	title := Title(loc, e.CalendarsOccurrenceOutput)
	var about []string
	for _, text := range []string{Place(e.CalendarsOccurrenceOutput), State(loc, e.CalendarsOccurrenceOutput)} {
		if text != "" {
			about = append(about, text)
		}
	}
	more := ""
	if len(about) > 0 {
		more = "  " + strings.Join(about, " · ")
	}
	hours := pad(hoursOn(loc, e, l.day), hoursWidth(loc))
	room := max(width-ansi.StringWidth(hours)-6, 1)
	title = ansi.Truncate(title, room, "…")
	more = ansi.Truncate(more, max(room-ansi.StringWidth(title), 0), "…")
	style := e.style()
	mark := "  "
	if selected {
		mark = theme.Info().Render("›") + " "
		style = style.Foreground(theme.Accent).Bold(true).Reverse(true)
	}
	return mark + e.dot() + " " + hours + " " + style.Render(title) + theme.Faint().Render(more)
}

// grid draws a month: a line of days' names, then its weeks.
func (v *View) grid(width, rows int) []string {
	theme, loc := v.env.Theme, v.env.Locale
	from, to := v.shown()
	column := max(width/weekDays, 1)
	var head strings.Builder
	for i := range weekDays {
		head.WriteString(pad(theme.Label().Render(weekday(loc, from.AddDate(0, 0, i))), column))
	}
	lines := []string{head.String()}
	weeks := 0
	for day := from; day.Before(to); day = day.AddDate(0, 0, weekDays) {
		weeks++
	}
	tall := max((rows-1)/weeks, 1)
	for w := range weeks {
		cells := make([][]string, weekDays)
		for i := range weekDays {
			cells[i] = v.cell(from.AddDate(0, 0, w*weekDays+i), column-1, tall)
		}
		for row := range tall {
			var text strings.Builder
			for i := range weekDays {
				text.WriteString(pad(cells[i][row], column))
			}
			lines = append(lines, text.String())
		}
	}
	return lines
}

// cell draws a day of the grid on tall lines: its number, then the events
// that fit and how many more there are.
func (v *View) cell(day time.Time, width, tall int) []string {
	theme, loc := v.env.Theme, v.env.Locale
	events := v.on(day)
	style := lipgloss.NewStyle()
	switch {
	case day.Equal(v.day):
		style = theme.Heading().Reverse(true)
	case day.Equal(when.Day(time.Now())):
		style = theme.Heading().Underline(true)
	case day.Month() != v.day.Month():
		style = theme.Faint()
	}
	lines := make([]string, tall)
	lines[0] = style.Render(fmt.Sprintf("%2d", day.Day()))
	fit := min(len(events), tall-1)
	if left := len(events) - fit; left > 0 {
		lines[0] += theme.Faint().Render(" +" + strconv.Itoa(left))
	}
	for i := range fit {
		e := *events[i]
		text := Title(loc, e.CalendarsOccurrenceOutput)
		if first, _ := Days(e.CalendarsOccurrenceOutput); width >= hourCell && !e.AllDay && first.Equal(day) {
			text = i18n.Clock(loc, e.Start.Local()) + " " + text
		}
		lines[i+1] = e.dot() + e.style().Render(ansi.Truncate(text, max(width-1, 1), "…"))
	}
	return lines
}

// details draws the event open, from the line scrolled to.
func (v *View) details(rows int) []string {
	loc, e := v.env.Locale, v.open.CalendarsOccurrenceOutput
	fields := []tui.Field{
		{Label: loc.Get("When"), Value: When(loc, e)},
		{Label: loc.Get("Calendar"), Value: v.open.dot() + " " + oneLine(v.open.CalendarName)},
	}
	add := func(label, text string) {
		if text != "" {
			fields = append(fields, tui.Field{Label: label, Value: text})
		}
	}
	add(loc.Get("Where"), Place(e))
	add(loc.Get("State"), State(loc, e))
	body := ""
	if d := e.Details; d != nil {
		if d.CreatedBy != nil {
			add(loc.Get("Organizer"), Person(v.names, *d.CreatedBy))
		}
		add(loc.Get("Invited"), strings.Join(Invited(loc, v.names, d.Attendees, d.ExternalAttendees), "\n"))
		add(loc.Get("Repeats"), Repeats(loc, value(d.Recurrence)))
		if d.CallEnabled {
			add(loc.Get("Call"), loc.Get("yes, joined in the apps"))
		}
		width, _ := v.size()
		body = ansi.Wrap(Clean(d.Description), width, "")
	}
	lines := strings.Split(strings.TrimRight(tui.Card(v.env.Theme, "", fields, body), "\n"), "\n")
	v.scroll = min(v.scroll, max(len(lines)-rows, 0))
	return lines[v.scroll:min(v.scroll+rows, len(lines))]
}

// footer is what was just done, else the keys.
func (v *View) footer() string {
	theme := v.env.Theme
	if v.status.Text == "" {
		return v.help.ShortHelpView(v.shortHelp())
	}
	switch v.status.Level {
	case tui.StatusBad:
		return theme.Bad().Render(oneLine(v.status.Text))
	case tui.StatusGood:
		return theme.Good().Render(v.status.Text)
	case tui.StatusInfo:
	}
	return theme.Info().Render(v.status.Text)
}

// dot is in the color of the event's calendar.
func (e Event) dot() string {
	style := lipgloss.NewStyle()
	if e.Color != "" {
		style = style.Foreground(lipgloss.Color(e.Color))
	}
	return style.Render("●")
}

// style strikes out what is cancelled or declined.
func (e Event) style() lipgloss.Style {
	declined := value(e.Answer) == string(api.CalendarsAttendeeOutputAnswerDeclined)
	return lipgloss.NewStyle().
		Strikethrough(declined || e.Status == api.CalendarsOccurrenceOutputStatusCancelled)
}

// hoursWidth is the width of the hours of an event, such as 09:00–10:00, or
// 9:00 AM–10:00 AM.
func hoursWidth(loc i18n.Locale) int {
	widest := i18n.Clock(loc, time.Date(2000, time.January, 1, 22, 0, 0, 0, time.UTC))
	return 2*ansi.StringWidth(widest) + 1
}

// hoursOn are the hours of e on one of its days.
func hoursOn(loc i18n.Locale, e Event, day time.Time) string {
	first, last := Days(e.CalendarsOccurrenceOutput)
	start, end := i18n.Clock(loc, e.Start.Local()), i18n.Clock(loc, e.End.Local())
	switch {
	case e.AllDay || (first.Before(day) && last.After(day)):
		return loc.Get("all day")
	case first.Equal(last):
		return start + "–" + end
	case first.Equal(day):
		return start + " →"
	default:
		return "→ " + end
	}
}

// pad fills text up to width.
func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(width-ansi.StringWidth(text), 0))
}
