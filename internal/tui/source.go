package tui

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Source is a full-screen text area on the source of a block (a Mermaid
// diagram, a formula): ctrl+s saves it and quits, esc leaves it as it was,
// asked twice when it changed. A save that fails says why and keeps the
// text.
type Source struct {
	env      Env
	title    string
	original string
	save     func(text string) error
	area     textarea.Model
	help     help.Model
	saveKey  key.Binding
	backKey  key.Binding

	// message is the line under the text: a failed save, a question.
	message string
	saving  bool
	// leaving is set once esc was pressed on a changed text.
	leaving       bool
	width, height int
}

// savedMsg is the end of a save.
type savedMsg struct{ err error }

// NewSource returns a text area on text, under title, which save saves;
// save runs off the event loop.
func NewSource(env Env, title, text string, save func(text string) error) *Source {
	s := &Source{
		env: env, title: title, original: text, save: save, area: textarea.New(), help: help.New(),
		saveKey: key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", env.Locale.Get("save"))),
		backKey: key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", env.Locale.Get("back"))),
	}
	s.help.Styles.ShortKey = env.Theme.Heading()
	s.help.Styles.ShortDesc = env.Theme.Faint()
	s.help.Styles.ShortSeparator = env.Theme.Faint()
	s.area.CharLimit = 0
	s.area.MaxHeight = 0
	s.area.SetValue(text)
	s.area.MoveToBegin()
	s.resize(env.Width, env.Height)
	return s
}

// Init shows the cursor.
func (s *Source) Init() tea.Cmd {
	return s.area.Focus()
}

// Update edits, saves and quits.
func (s *Source) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.resize(msg.Width, msg.Height)
		return s, nil
	case savedMsg:
		s.saving = false
		if msg.err == nil {
			return s, tea.Quit
		}
		s.message = msg.err.Error()
		return s, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return s, tea.Interrupt
		}
		if s.saving {
			return s, nil
		}
		if handled, cmd := s.key(msg); handled {
			return s, cmd
		}
	case tea.PasteMsg:
		if s.saving {
			return s, nil
		}
	}
	var cmd tea.Cmd
	s.area, cmd = s.area.Update(msg)
	return s, cmd
}

// View draws the title, the text, the message and the keys.
func (s *Source) View() tea.View {
	message := s.env.Theme.Bad().Render(s.line(s.message))
	if s.saving {
		message = s.env.Theme.Faint().Render(s.line(s.env.Locale.Get("Saving…")))
	}
	v := tea.NewView(strings.Join([]string{
		s.env.Theme.Heading().Render(s.line(s.title)),
		s.area.View(),
		message,
		s.help.ShortHelpView([]key.Binding{s.saveKey, s.backKey}),
	}, "\n"))
	v.AltScreen = true
	return v
}

// key handles the keys that aren't the text's.
func (s *Source) key(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	leaving := s.leaving
	s.leaving = false
	switch {
	case key.Matches(msg, s.saveKey):
		text := s.area.Value()
		if text == s.original {
			return true, tea.Quit
		}
		s.saving, s.message = true, ""
		return true, func() tea.Msg { return savedMsg{s.save(text)} }
	case key.Matches(msg, s.backKey):
		if leaving || s.area.Value() == s.original {
			return true, tea.Quit
		}
		s.leaving = true
		s.message = s.env.Locale.Get("Not saved: esc again leaves without your changes")
		return true, nil
	}
	s.message = ""
	return false, nil
}

// line is text on one line, cut to the terminal's width.
func (s *Source) line(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if s.width > 0 {
		text = ansi.Truncate(text, s.width, "…")
	}
	return text
}

func (s *Source) resize(width, height int) {
	s.width, s.height = width, height
	if width > 0 {
		s.area.SetWidth(width)
	}
	if height > 0 {
		// The title, the message and the keys.
		s.area.SetHeight(max(height-3, 1))
	}
}
