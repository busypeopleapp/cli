package tui_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/tui"
)

func TestResolveDark(t *testing.T) {
	t.Parallel()
	asked := 0
	detect := func() bool {
		asked++
		return false
	}
	dark, err := tui.ResolveDark(tui.ThemeDark, detect)
	require.NoError(t, err)
	assert.True(t, dark)
	dark, err = tui.ResolveDark(tui.ThemeLight, detect)
	require.NoError(t, err)
	assert.False(t, dark)
	assert.Zero(t, asked, "a preference is not detected")
	dark, err = tui.ResolveDark(tui.ThemeAuto, detect)
	require.NoError(t, err)
	assert.False(t, dark)
	assert.Equal(t, 1, asked)
	_, err = tui.ResolveDark("blue", detect)
	require.ErrorIs(t, err, tui.ErrInvalidTheme)
}

func TestNewTheme(t *testing.T) {
	t.Parallel()
	light, dark := tui.NewTheme(false), tui.NewTheme(true)
	assert.Equal(t, "light", light.GlamourStyle())
	assert.Equal(t, "dark", dark.GlamourStyle())
	assert.NotEqual(t, light.Accent, dark.Accent)
}
