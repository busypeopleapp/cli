package agenda

import (
	"charm.land/bubbles/v2/key"

	"busypeople.tech/cli/internal/i18n"
)

// keys are the keys of the view, their help translated.
type keys struct {
	Exit, Quit, Back       key.Binding
	Up, Down, Left, Right  key.Binding
	Prev, Next, Today      key.Binding
	Day, Week, Month       key.Binding
	Open, Browse, Reload   key.Binding
	Around, Turn, Calendar key.Binding
	Scroll                 key.Binding
}

func newKeys(loc i18n.Locale) keys {
	bind := func(help, text string, names ...string) key.Binding {
		return key.NewBinding(key.WithKeys(names...), key.WithHelp(help, text))
	}
	return keys{
		Exit:   bind("ctrl+c", loc.Get("quit"), "ctrl+c"),
		Quit:   bind("q", loc.Get("quit"), "q", "esc"),
		Back:   bind("esc", loc.Get("back"), "esc", "q", "enter"),
		Up:     bind("↑", loc.Get("up"), "up", "k"),
		Down:   bind("↓", loc.Get("down"), "down", "j"),
		Left:   bind("←", loc.Get("previous"), "left", "h"),
		Right:  bind("→", loc.Get("next"), "right", "l"),
		Prev:   bind("p", loc.Get("previous"), "p", "pgup"),
		Next:   bind("n", loc.Get("next"), "n", "pgdown"),
		Today:  bind("t", loc.Get("today"), "t"),
		Day:    bind("d", loc.Get("day"), "d"),
		Week:   bind("w", loc.Get("week"), "w"),
		Month:  bind("m", loc.Get("month"), "m"),
		Open:   bind("enter/o", loc.Get("open"), "enter", "o"),
		Browse: bind("W", loc.Get("browser"), "W"),
		Reload: bind("r", loc.Get("reload"), "r"),
		// These only show several keys at once in the help line.
		Around:   bind("↑↓", loc.Get("select"), "up"),
		Scroll:   bind("↑↓", loc.Get("scroll"), "up"),
		Turn:     bind("←→", loc.Get("previous, next"), "left"),
		Calendar: bind("←↑↓→", loc.Get("select"), "left"),
	}
}

// shortHelp are the keys that do something now.
func (v *View) shortHelp() []key.Binding {
	k := v.keys
	switch {
	case v.open != nil:
		return []key.Binding{k.Back, k.Scroll, k.Browse}
	case v.span == Month:
		return []key.Binding{k.Quit, k.Calendar, k.Open, k.Prev, k.Next, k.Today, k.Day, k.Week, k.Reload}
	case v.span == Day:
		return []key.Binding{k.Quit, k.Around, k.Turn, k.Open, k.Today, k.Week, k.Month, k.Browse, k.Reload}
	default:
		return []key.Binding{k.Quit, k.Around, k.Turn, k.Open, k.Today, k.Day, k.Month, k.Browse, k.Reload}
	}
}
