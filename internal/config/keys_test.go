package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/config"
)

func TestKeys(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	theme, ok := config.FindKey("theme")
	require.True(t, ok)
	require.NoError(t, theme.Set(cfg, "dark"))
	assert.Equal(t, "dark", cfg.Theme)
	assert.Equal(t, "dark", theme.Get(cfg))
	require.ErrorIs(t, theme.Set(cfg, "blue"), config.ErrInvalidValue)
	assert.Equal(t, "dark", cfg.Theme, "a refused value changes nothing")
	require.NoError(t, theme.Set(cfg, ""))
	assert.Empty(t, cfg.Theme)

	editor, ok := config.FindKey("editor")
	require.True(t, ok)
	require.NoError(t, editor.Set(cfg, "code --wait"), "any editor")
	assert.Equal(t, "code --wait", cfg.Editor)

	_, ok = config.FindKey("aliases")
	assert.False(t, ok, "aliases are bp alias's")
}
