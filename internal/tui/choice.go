package tui

import (
	"context"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// Choose asks a question answered with one key, on one line, and gives the
// place of the answer pressed among answers. Esc and ctrl+c leave it with
// ErrAborted; the other keys do nothing.
func Choose(ctx context.Context, env Env, title string, answers ...key.Binding) (int, error) {
	m := &choice{env: env, title: title, answers: answers, chosen: -1, leave: key.NewBinding(
		key.WithKeys("esc", "ctrl+c"), key.WithHelp("esc", env.Locale.Get("quit")))}
	if _, err := env.Run(ctx, m); err != nil {
		return -1, err
	}
	if m.chosen < 0 {
		return -1, ErrAborted
	}
	return m.chosen, nil
}

// Answers shows the keys that answer a question, with what each does.
func Answers(theme Theme, answers ...key.Binding) string {
	shown := make([]string, len(answers))
	for i, a := range answers {
		shown[i] = theme.Heading().Render(a.Help().Key) + " " + theme.Faint().Render(a.Help().Desc)
	}
	return strings.Join(shown, "  ")
}

// choice is the question of Choose.
type choice struct {
	env     Env
	title   string
	answers []key.Binding
	leave   key.Binding
	chosen  int
	done    bool
}

func (*choice) Init() tea.Cmd { return nil }

func (m *choice) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok || m.done {
		return m, nil
	}
	for i, a := range m.answers {
		if key.Matches(k, a) {
			m.chosen = i
		}
	}
	m.done = m.chosen >= 0 || key.Matches(k, m.leave)
	if m.done {
		return m, tea.Quit
	}
	return m, nil
}

// View is the question; nothing once it is answered.
func (m *choice) View() tea.View {
	if m.done {
		return tea.NewView("")
	}
	return tea.NewView(m.env.Theme.Heading().Render(m.title) + "  " +
		Answers(m.env.Theme, append(slices.Clip(m.answers), m.leave)...))
}
