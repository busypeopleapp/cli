package editor_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/editor"
	"busypeople.tech/cli/internal/testhelpers"
)

func TestFind(t *testing.T) {
	t.Parallel()
	env := map[string]string{"VISUAL": "code --wait", "EDITOR": "nano"}
	getenv := func(name string) string { return env[name] }

	line, from := editor.Find("vim", getenv)
	assert.Equal(t, []string{"vim", "config.toml"}, []string{line, from})
	line, from = editor.Find("", getenv)
	assert.Equal(t, []string{"code --wait", "$VISUAL"}, []string{line, from})
	delete(env, "VISUAL")
	line, from = editor.Find("", getenv)
	assert.Equal(t, []string{"nano", "$EDITOR"}, []string{line, from})
	delete(env, "EDITOR")
	line, from = editor.Find("", getenv)
	assert.Empty(t, from)
	if runtime.GOOS == "windows" {
		assert.Equal(t, "notepad", line)
	} else {
		assert.Equal(t, "vi", line)
	}
}

func TestRun(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "file.txt")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	var out bytes.Buffer
	require.NoError(t, editor.Run(t.Context(), testhelpers.Editor(t, "edited"), path, nil, &out, &out))
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "edited", strings.TrimSpace(string(content)))

	require.ErrorIs(t, editor.Run(t.Context(), "", path, nil, &out, &out), editor.ErrNoEditor)
	require.ErrorIs(t, editor.Run(t.Context(), "no-such-editor-bp", path, nil, &out, &out), editor.ErrNoEditor)
}
