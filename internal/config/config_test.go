package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/config"
)

func TestDir(t *testing.T) {
	t.Parallel()
	env := map[string]string{}
	getenv := func(name string) string { return env[name] }

	dir, err := config.Dir("/flag/dir", getenv)
	require.NoError(t, err)
	assert.Equal(t, absolute(t, "/flag/dir"), dir)

	env["BP_CONFIG_DIR"] = "/env/dir"
	dir, err = config.Dir("", getenv)
	require.NoError(t, err)
	assert.Equal(t, absolute(t, "/env/dir"), dir)

	delete(env, "BP_CONFIG_DIR")
	dir, err = config.Dir("", getenv)
	require.NoError(t, err)
	assert.Equal(t, config.FolderName, filepath.Base(dir))
}

func TestCacheDir(t *testing.T) {
	t.Parallel()
	env := map[string]string{"BP_CACHE_DIR": "/env/cache"}
	getenv := func(name string) string { return env[name] }

	dir, err := config.CacheDir(getenv)
	require.NoError(t, err)
	assert.Equal(t, absolute(t, "/env/cache"), dir)

	delete(env, "BP_CACHE_DIR")
	if os.PathSeparator == '/' {
		env["XDG_CACHE_HOME"] = "/xdg/cache"
		dir, err = config.CacheDir(getenv)
		require.NoError(t, err)
		assert.Equal(t, "/xdg/cache/busypeople", dir)
		delete(env, "XDG_CACHE_HOME")
	}

	dir, err = config.CacheDir(getenv)
	require.NoError(t, err)
	assert.Equal(t, config.FolderName, filepath.Base(dir))
}

func TestLoadSave(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "busypeople")

	cfg, err := config.Load(dir)
	require.NoError(t, err)
	assert.Equal(t, &config.Config{}, cfg)

	cfg.Editor = "vim"
	cfg.Aliases = map[string]string{"mine": "tasks ls --assignee me"}
	require.NoError(t, config.Save(dir, cfg))

	info, err := os.Stat(filepath.Join(dir, config.FileName))
	require.NoError(t, err)
	if os.PathSeparator == '/' {
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	got, err := config.Load(dir)
	require.NoError(t, err)
	assert.Equal(t, cfg, got)
}

func TestLoadInvalid(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, config.FileName), []byte("editor = "), 0o600))
	_, err := config.Load(dir)
	require.Error(t, err)
}

// absolute is path as bp gives it back: with the drive on Windows.
func absolute(t *testing.T, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	require.NoError(t, err)
	return abs
}
