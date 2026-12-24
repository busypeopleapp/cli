package tui

import (
	tea "charm.land/bubbletea/v2"
)

// Copy returns a command that copies the text text returns to the
// clipboard (OSC 52, which the terminal may refuse), and says so in a
// Table's footer; its error, or that there is nothing to copy when the
// text is empty, is said there instead.
func Copy(env Env, text func() (string, error)) tea.Cmd {
	return func() tea.Msg {
		s, err := text()
		switch {
		case err != nil:
			return StatusMsg{Text: err.Error(), Level: StatusBad}
		case s == "":
			return StatusMsg{Text: env.Locale.Get("Nothing to copy"), Level: StatusInfo}
		}
		copied := StatusMsg{Text: env.Locale.Get("Copied: %s", s), Level: StatusGood}
		return tea.BatchMsg{tea.SetClipboard(s), func() tea.Msg { return copied }}
	}
}
