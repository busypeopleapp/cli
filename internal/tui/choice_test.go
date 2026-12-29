package tui_test

import (
	"bytes"
	"testing"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/testhelpers"
	"busypeople.tech/cli/internal/tui"
)

func TestChoose(t *testing.T) {
	t.Parallel()
	answers := []key.Binding{
		key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open in bp")),
		key.NewBinding(key.WithKeys("w"), key.WithHelp("w", "open on the web")),
	}
	choose := func(keys ...string) (int, string, error) {
		env := testhelpers.TUIEnv(t)
		var out bytes.Buffer
		env.In, env.Out = testhelpers.Keys(keys...), &out
		n, err := tui.Choose(t.Context(), env, "Notes", answers...)
		return n, out.String(), err
	}
	n, shown, err := choose("o")
	require.NoError(t, err)
	assert.Equal(t, 0, n)
	assert.Contains(t, ansi.Strip(shown), "Notes  o open in bp  w open on the web  esc quit")
	n, _, err = choose("x", "w")
	require.NoError(t, err)
	assert.Equal(t, 1, n, "another key does nothing")
	for _, leave := range []string{"\x1b", "\x03"} {
		_, _, err = choose(leave)
		require.ErrorIs(t, err, tui.ErrAborted)
	}
}
