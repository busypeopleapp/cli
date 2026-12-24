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

func TestCopy(t *testing.T) {
	t.Parallel()
	env := testhelpers.TUIEnv(t)

	batch, ok := tui.Copy(env, func() (string, error) { return "bp t show 124", nil })().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, batch, 2)
	assert.NotNil(t, batch[0]())
	assert.Equal(t, tui.StatusMsg{Text: "Copied: bp t show 124", Level: tui.StatusGood}, batch[1]())

	assert.Equal(t, tui.StatusMsg{Text: "Nothing to copy", Level: tui.StatusInfo},
		tui.Copy(env, func() (string, error) { return "", nil })())
	assert.Equal(t, tui.StatusMsg{Text: "gone", Level: tui.StatusBad},
		tui.Copy(env, func() (string, error) { return "", errors.New("gone") })())
}

func TestTableStatus(t *testing.T) {
	t.Parallel()
	table := newTable(t)
	table.Update(tui.StatusMsg{Text: "Copied: bp t show 124", Level: tui.StatusGood})
	assert.Contains(t, view(table), "Copied: bp t show 124")
	assert.NotContains(t, view(table), "3 of 3")
	send(table, "down")
	assert.Contains(t, view(table), "3 of 3", "a key clears the status")
}
