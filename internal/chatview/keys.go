package chatview

import (
	"slices"

	"charm.land/bubbles/v2/key"

	"busypeople.tech/cli/internal/i18n"
)

// keys are the keys of the view, their help translated.
type keys struct {
	Exit, Quit, Yes            key.Binding
	PageUp, PageDown           key.Binding
	PrevChat, NextChat         key.Binding
	Up, Down, Top, Bottom      key.Binding
	Next, Prev, Back, Enter    key.Binding
	Open, Filter               key.Binding
	Send, Newline, Tab, Cancel key.Binding
	Editor, Attach             key.Binding
	Write, Thread, Reply       key.Binding
	React, Edit, Delete, Pin   key.Binding
	Copy, Browse, Vote, Poll   key.Binding
	Act                        key.Binding
}

func newKeys(loc i18n.Locale) keys {
	bind := func(help, text string, names ...string) key.Binding {
		return key.NewBinding(key.WithKeys(names...), key.WithHelp(help, text))
	}
	return keys{
		Exit:     bind("ctrl+c", loc.Get("quit"), "ctrl+c"),
		Quit:     bind("q", loc.Get("quit"), "q"),
		Yes:      bind("y", loc.Get("yes"), "y", "Y", "o", "O"),
		PageUp:   bind("pgup", loc.Get("page up"), "pgup"),
		PageDown: bind("pgdn", loc.Get("page down"), "pgdown"),
		PrevChat: bind("alt+↑", loc.Get("previous chat"), "alt+up"),
		NextChat: bind("alt+↓", loc.Get("next chat"), "alt+down"),
		Up:       bind("↑/k", loc.Get("up"), "up", "k"),
		Down:     bind("↓/j", loc.Get("down"), "down", "j"),
		Top:      bind("g", loc.Get("top"), "home", "g"),
		Bottom:   bind("G", loc.Get("bottom"), "end", "G"),
		Next:     bind("tab", loc.Get("chats"), "tab"),
		Prev:     bind("shift+tab", loc.Get("messages"), "shift+tab"),
		Back:     bind("esc", loc.Get("back"), "esc"),
		Enter:    bind("enter", loc.Get("open"), "enter"),
		Open:     bind("enter/o", loc.Get("open"), "enter", "o", "right", "l"),
		Filter:   bind("/", loc.Get("filter"), "/"),
		Send:     bind("enter", loc.Get("send"), "enter"),
		Newline:  bind("alt+enter", loc.Get("new line"), "alt+enter", "shift+enter", "ctrl+j"),
		Tab:      bind("tab", loc.Get("@name, or chats"), "tab"),
		Cancel:   bind("esc", loc.Get("messages"), "esc"),
		Editor:   bind("ctrl+e", loc.Get("editor"), "ctrl+e"),
		Attach:   bind("ctrl+f", loc.Get("send a file"), "ctrl+f"),
		Write:    bind("i", loc.Get("write"), "i", "tab"),
		Thread:   bind("enter/o", loc.Get("thread"), "enter", "o", "t"),
		Reply:    bind("r", loc.Get("reply"), "r"),
		React:    bind("+", loc.Get("react"), "+"),
		Edit:     bind("e", loc.Get("edit"), "e"),
		Delete:   bind("d", loc.Get("delete"), "d"),
		Pin:      bind("p", loc.Get("pin"), "p"),
		Copy:     bind("c", loc.Get("copy"), "c"),
		Browse:   bind("w", loc.Get("browser"), "w"),
		Vote:     bind("v", loc.Get("vote"), "v"),
		Act:      bind("a", loc.Get("use a button"), "a"),
		Poll:     bind("ctrl+p", loc.Get("new poll"), "ctrl+p"),
	}
}

// shown are the keys the help line gives for the part in focus.
func (v *View) shown() []key.Binding {
	k := v.keys
	switch v.focus {
	case onChats:
		return []key.Binding{k.Open, k.Up, k.Down, k.Filter, k.Write, k.Browse, k.Quit}
	case onMessages:
		list := []key.Binding{
			k.Thread, k.Reply, k.React, k.Edit, k.Delete, k.Pin, k.Copy, k.Browse, k.Write, k.Back, k.Quit,
		}
		if m := v.selected(); m != nil && m.Poll != nil && !m.Poll.Closed {
			list = slices.Insert(list, 0, k.Vote)
		}
		if v.onlySends() {
			list = slices.DeleteFunc(list, func(b key.Binding) bool {
				return slices.ContainsFunc([]key.Binding{k.Reply, k.Edit, k.Write}, func(not key.Binding) bool {
					return b.Help() == not.Help()
				})
			})
		}
		if m := v.selected(); m != nil && len(v.usable(m)) > 0 {
			list = slices.Insert(list, 0, k.Act)
		}
		return list
	case onText:
	}
	if v.onlySends() {
		return []key.Binding{k.Cancel, k.Next, k.NextChat, k.PageUp, k.Exit}
	}
	return []key.Binding{k.Send, k.Newline, k.Cancel, k.Tab, k.Attach, k.Poll, k.Editor, k.NextChat, k.PageUp, k.Exit}
}
