package tui

import (
	"charm.land/bubbles/v2/key"

	"busypeople.tech/cli/internal/i18n"
)

// Keys are the key bindings the components share, with translated help.
type Keys struct {
	Up      key.Binding
	Down    key.Binding
	PageUp  key.Binding
	PageDn  key.Binding
	Top     key.Binding
	Bottom  key.Binding
	Filter  key.Binding
	Sort    key.Binding
	Reverse key.Binding
	Open    key.Binding
	Preview key.Binding
	Back    key.Binding
	Quit    key.Binding
}

// NewKeys returns the shared key bindings, their help in loc's language.
func NewKeys(loc i18n.Locale) Keys {
	return Keys{
		Up:     key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", loc.Get("up"))),
		Down:   key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", loc.Get("down"))),
		PageUp: key.NewBinding(key.WithKeys("pgup", "b", "u"), key.WithHelp("b/pgup", loc.Get("page up"))),
		PageDn: key.NewBinding(
			key.WithKeys("pgdown", "space", "f", "d"),
			key.WithHelp("f/pgdn", loc.Get("page down")),
		),
		Top:     key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g/home", loc.Get("top"))),
		Bottom:  key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G/end", loc.Get("bottom"))),
		Filter:  key.NewBinding(key.WithKeys("/"), key.WithHelp("/", loc.Get("filter"))),
		Sort:    key.NewBinding(key.WithKeys("s"), key.WithHelp("s", loc.Get("sort"))),
		Reverse: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", loc.Get("reverse"))),
		Open:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", loc.Get("open"))),
		Preview: key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("ctrl+o", loc.Get("preview"))),
		Back:    key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", loc.Get("back"))),
		Quit:    key.NewBinding(key.WithKeys("q", "esc", "ctrl+c"), key.WithHelp("q", loc.Get("quit"))),
	}
}
