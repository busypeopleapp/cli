package tui_test

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

// quits tells whether cmd ends the program.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestSource(t *testing.T) {
	t.Parallel()
	var saved []string
	fail := errors.New("the page changed")
	s := tui.NewSource(testhelpers.TUIEnv(t), "Mermaid diagram", "flowchart LR", func(text string) error {
		saved = append(saved, text)
		return fail
	})
	s.Init()
	press := func(msg tea.KeyPressMsg) tea.Cmd {
		_, cmd := s.Update(msg)
		return cmd
	}
	letter := tea.KeyPressMsg{Code: 'x', Text: "x"}
	save := tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	esc := tea.KeyPressMsg{Code: tea.KeyEscape}

	assert.Contains(t, view(s), "Mermaid diagram")
	assert.Contains(t, view(s), "flowchart LR")
	assert.True(t, quits(press(esc)), "esc leaves a text that didn't change")
	assert.True(t, quits(press(save)), "nothing to save")
	assert.Empty(t, saved)

	press(letter)
	assert.False(t, quits(press(esc)))
	assert.Contains(t, view(s), "Not saved")
	press(letter)
	assert.NotContains(t, view(s), "Not saved")

	cmd := press(save)
	require.NotNil(t, cmd)
	assert.Contains(t, view(s), "Saving…")
	press(letter)
	s.Update(cmd())
	assert.Equal(t, []string{"xxflowchart LR"}, saved, "no key changes the text while it is saved")
	assert.Contains(t, view(s), "the page changed", "a save that fails keeps the text")
	assert.Contains(t, view(s), "xxflowchart LR")

	fail = nil
	_, cmd = s.Update(press(save)())
	assert.True(t, quits(cmd))
	press(letter)
	press(esc)
	assert.True(t, quits(press(esc)), "esc twice leaves without the changes")
}
