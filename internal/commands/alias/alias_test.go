package alias_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/alias"
	"busypeople.tech/cli/internal/commands/config"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

var commands = []app.CommandFunc{alias.Command, config.Command}

func env(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{"BP_CONFIG_DIR": t.TempDir()}
}

func run(t *testing.T, e map[string]string, args ...string) (int, string, string) {
	t.Helper()
	return testhelpers.Run(t, e, commands, args...)
}

func TestSetListRemove(t *testing.T) {
	t.Parallel()
	e := env(t)
	code, _, stderr := run(t, e, "alias", "set", "theme", "config get theme", "-n")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "bp theme now runs bp config get theme\n", stderr)

	// Words given apart are joined, quoted where needed.
	code, _, stderr = run(t, e, "alias", "set", "say", "config", "set", "pager", "less -R", "-n")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "bp say now runs bp config set pager 'less -R'\n", stderr)

	code, stdout, stderr := run(t, e, "alias", "ls", "--json")
	require.Equal(t, exitcode.OK, code, stderr)
	var list []alias.Alias
	require.NoError(t, json.Unmarshal([]byte(stdout), &list))
	assert.Equal(t, []alias.Alias{
		{Name: "say", Expansion: "config set pager 'less -R'"},
		{Name: "theme", Expansion: "config get theme"},
	}, list)

	code, _, stderr = run(t, e, "alias", "rm", "say", "-n")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "alias say removed\n", stderr)
	code, _, stderr = run(t, e, "alias", "rm", "say", "-n")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "no alias say")
}

func TestExpansion(t *testing.T) {
	t.Parallel()
	e := env(t)
	code, _, stderr := run(t, e, "alias", "set", "pg", "config set pager", "-n")
	require.Equal(t, exitcode.OK, code, stderr)

	// The words after the alias follow its expansion; flags too.
	code, _, stderr = run(t, e, "pg", "most", "-n")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "pager set to most\n", stderr)
	content, err := os.ReadFile(filepath.Join(e["BP_CONFIG_DIR"], "config.toml"))
	require.NoError(t, err)
	assert.Contains(t, string(content), `pager = "most"`)
}

func TestRefused(t *testing.T) {
	t.Parallel()
	e := env(t)
	for _, tc := range []struct {
		args   []string
		stderr string
	}{
		{[]string{"config", "path"}, "config is a command of bp"},
		{[]string{"help", "config"}, "help is a command of bp"},
		{[]string{"-x", "config"}, "-x can't be an alias"},
		{[]string{"a b", "config"}, "a b can't be an alias"},
		{[]string{"mine", `config "get`}, "is not a command line"},
		{[]string{"mine"}, "give a name and what it stands for"},
	} {
		code, _, stderr := run(t, e, append([]string{"alias", "set", "-n", "--"}, tc.args...)...)
		assert.Equal(t, exitcode.Usage, code, tc.args)
		assert.Contains(t, stderr, tc.stderr, tc.args)
	}
}

// An alias saved by hand that can't be split stops bp with a usage error.
func TestBroken(t *testing.T) {
	t.Parallel()
	e := env(t)
	require.NoError(t, os.WriteFile(
		filepath.Join(e["BP_CONFIG_DIR"], "config.toml"),
		[]byte("[aliases]\nmine = \"config 'get\"\n"),
		0o600,
	))
	code, _, stderr := run(t, e, "mine", "-n")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "the alias mine is broken: unclosed quote")
}
