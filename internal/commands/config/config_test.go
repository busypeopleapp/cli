package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/config"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

var commands = []app.CommandFunc{config.Command}

// env returns an environment with its own config folder.
func env(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{"BP_CONFIG_DIR": t.TempDir(), "PATH": os.Getenv("PATH")}
}

func read(t *testing.T, e map[string]string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(e["BP_CONFIG_DIR"], "config.toml"))
	require.NoError(t, err)
	return string(content)
}

func TestSetGetUnset(t *testing.T) {
	t.Parallel()
	e := env(t)
	code, _, stderr := testhelpers.Run(t, e, commands, "config", "set", "theme", "dark", "-n")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "theme set to dark\n", stderr)
	assert.Contains(t, read(t, e), `theme = "dark"`)

	code, stdout, _ := testhelpers.Run(t, e, commands, "cfg", "get", "theme", "-n")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, "dark\n", stdout)

	code, stdout, _ = testhelpers.Run(t, e, commands, "config", "get", "theme", "--json")
	require.Equal(t, exitcode.OK, code)
	var pref config.Preference
	require.NoError(t, json.Unmarshal([]byte(stdout), &pref))
	assert.Equal(t, config.Preference{Key: "theme", Value: "dark"}, pref)

	code, _, stderr = testhelpers.Run(t, e, commands, "config", "unset", "theme", "-n")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, "theme is back to its default\n", stderr)
	assert.NotContains(t, read(t, e), "theme")
}

func TestSetWrong(t *testing.T) {
	t.Parallel()
	e := env(t)
	code, _, stderr := testhelpers.Run(t, e, commands, "config", "set", "theme", "blue", "-n")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "theme takes light, dark")

	code, _, stderr = testhelpers.Run(t, e, commands, "config", "set", "colour", "blue", "-n")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "no preference colour")

	code, _, stderr = testhelpers.Run(t, e, commands, "config", "set", "theme", "-n")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "give a key and its value")
}

func TestList(t *testing.T) {
	t.Parallel()
	e := env(t)
	code, _, stderr := testhelpers.Run(t, e, commands, "config", "set", "pager", "less -R", "-n")
	require.Equal(t, exitcode.OK, code, stderr)

	code, stdout, stderr := testhelpers.Run(t, e, commands, "config", "ls", "--json")
	require.Equal(t, exitcode.OK, code, stderr)
	var prefs []config.Preference
	require.NoError(t, json.Unmarshal([]byte(stdout), &prefs))
	require.Len(t, prefs, 7)
	assert.Equal(t, config.Preference{Key: "default-project"}, prefs[5])
	assert.Equal(t, config.Preference{Key: "editor"}, prefs[0])
	assert.Equal(t, config.Preference{Key: "pager", Value: "less -R"}, prefs[1])

	code, stdout, _ = testhelpers.Run(t, e, commands, "config", "list", "-n")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "(default)")
	assert.Contains(t, stdout, "less -R")
}

func TestPath(t *testing.T) {
	t.Parallel()
	e := env(t)
	code, stdout, _ := testhelpers.Run(t, e, commands, "config", "path", "-n")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, e["BP_CONFIG_DIR"]+"\n", stdout)
}

func TestEdit(t *testing.T) {
	t.Parallel()
	e := env(t)
	e["EDITOR"] = testhelpers.Editor(t, `pager = "most"`)
	code, _, stderr := testhelpers.Run(t, e, commands, "config", "edit", "-n")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, read(t, e), `pager = "most"`, "the file is created, then edited")

	// The editor leaves a wrong value: bp tells it.
	e["EDITOR"] = testhelpers.Editor(t, `theme = "blue"`)
	code, _, stderr = testhelpers.Run(t, e, commands, "config", "edit", "-n")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, `theme is "blue", it takes light, dark: run bp config edit again`)

	e["EDITOR"] = "no-such-editor-bp"
	code, _, stderr = testhelpers.Run(t, e, commands, "config", "edit", "-n")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "no editor no-such-editor-bp")
}

// A broken config.toml doesn't stop bp config: it is how it gets fixed.
func TestBrokenConfig(t *testing.T) {
	t.Parallel()
	e := env(t)
	require.NoError(
		t,
		os.WriteFile(filepath.Join(e["BP_CONFIG_DIR"], "config.toml"), []byte("theme = \"blue\"\n"), 0o600),
	)

	code, stdout, _ := testhelpers.Run(t, e, commands, "config", "path", "-n")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, e["BP_CONFIG_DIR"]+"\n", stdout)

	code, _, stderr := testhelpers.Run(t, e, commands, "config", "set", "pager", "less", "-n")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "fix it with bp config edit")

	// The file is opened as it is, for the user to fix.
	e["EDITOR"] = testhelpers.Editor(t, "# looked at")
	code, _, _ = testhelpers.Run(t, e, commands, "config", "edit", "-n")
	assert.Equal(t, exitcode.Failure, code, "still broken")
	assert.Equal(t, "theme = \"blue\"\n# looked at\n", read(t, e))
}
