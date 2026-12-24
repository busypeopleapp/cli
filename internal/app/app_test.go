package app_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/exitcode"
)

func run(t *testing.T, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	if env == nil {
		env = map[string]string{}
	}
	if _, ok := env["BP_CONFIG_DIR"]; !ok {
		env["BP_CONFIG_DIR"] = t.TempDir()
	}
	var stdout, stderr bytes.Buffer
	sys := app.System{
		Getenv: func(name string) string { return env[name] },
		Stdin:  strings.NewReader(""),
		Stdout: &stdout,
		Stderr: &stderr,
	}
	code := app.Run(t.Context(), sys, append([]string{app.Name}, args...))
	return code, stdout.String(), stderr.String()
}

func TestVersionJSON(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := run(t, nil, "--config-dir", t.TempDir(), "version", "--json")
	require.Equal(t, exitcode.OK, code, stderr)
	var info app.VersionInfo
	require.NoError(t, json.Unmarshal([]byte(stdout), &info))
	assert.Equal(t, runtime.Version(), info.Go)
	assert.Equal(t, runtime.GOOS, info.OS)
}

func TestVersionFlag(t *testing.T) {
	t.Parallel()
	code, stdout, _ := run(t, nil, "--config-dir", t.TempDir(), "--version", "--jq", ".arch")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, "\""+runtime.GOARCH+"\"\n", stdout)
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()
	code, _, stderr := run(t, nil, "--config-dir", t.TempDir(), "--unknown")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "unknown")

	code, _, stderr = run(t, nil, "--config-dir", t.TempDir(), "--json", "--jsonl", "version")
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "--jsonl")
}

func TestFrench(t *testing.T) {
	t.Parallel()
	code, stdout, _ := run(t, map[string]string{"LANG": "fr_FR.UTF-8"}, "--config-dir", t.TempDir(), "--help")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "Afficher la version de bp")

	code, stdout, _ = run(t, map[string]string{"LANG": "fr_FR.UTF-8"}, "--lang", "en", "--help")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "Print the version of bp")
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"bash", "zsh", "fish", "pwsh"} {
		code, stdout, stderr := run(t, nil, "--config-dir", t.TempDir(), "completion", shell)
		require.Equal(t, exitcode.OK, code, stderr)
		assert.NotEmpty(t, stdout, shell)
		if shell == "zsh" {
			assert.Contains(t, stdout, "_bp() {\n\t[[ -n \"${words[1]}\" ]] || return 1",
				"no completion in a comment, after an unquoted #")
		}
		// bp matches the word being typed, names included; fish does it itself.
		assert.Equal(t, shell != "fish", strings.Contains(stdout, "BP_COMPLETION_WORD"), shell)
		// Values matched by name: a menu in zsh, the word kept in bash, not
		// the common start of their ids (scripts/completion/names.exp).
		switch shell {
		case "zsh":
			assert.Contains(t, stdout, "compstate[insert]=menu")
		case "bash":
			assert.Contains(t, stdout, `COMPREPLY+=("${cur}")`)
		}
	}
}

func TestCompletionWord(t *testing.T) {
	t.Parallel()
	env := map[string]string{"BP_COMPLETION_WORD": "fran"}
	code, stdout, stderr := run(t, env, "--lang", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "fr:Français\n", stdout)
}

func TestCompletionValues(t *testing.T) {
	t.Parallel()
	const complete = "--generate-shell-completion"
	code, stdout, stderr := run(t, nil, "--lang", complete)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "en:English\nfr:Français\n", stdout)

	_, stdout, _ = run(t, nil, "version", "--time", complete)
	assert.Equal(t, "--timeout:request timeout, as a duration (45s, 2m)\n", stdout)

	_, stdout, _ = run(t, nil, complete)
	assert.Contains(t, stdout, "completion:Print the completion script of a shell")

	_, stdout, _ = run(t, map[string]string{"LANG": "fr_FR.UTF-8"}, "completion", complete)
	assert.Contains(t, stdout, "bash:Afficher le script de complétion de bash\n")

	// A broken config still completes, silently.
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.toml"), []byte("theme = 'blue'"), 0o600))
	code, stdout, stderr = run(t, map[string]string{"BP_CONFIG_DIR": dir}, "--lang", complete)
	assert.Equal(t, exitcode.OK, code)
	assert.Equal(t, "en:English\nfr:Français\n", stdout)
	assert.Empty(t, stderr)
}

func TestHelp(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := run(t, nil, "version", "--help")
	require.Equal(t, exitcode.OK, code, stderr)
	for _, want := range []string{
		"NAME:\n   bp version - Print the version of bp\n",
		"USAGE:\n   bp version [options]\n",
		"OPTIONS:\n   --help, -h  show help\n",
		"GLOBAL OPTIONS:\n",
		"--timeout <duration>",
		"(default: 30s) [$BP_TIMEOUT]",
		"\nMORE HELP:\n   Guides and examples: https://docs.busypeople.app/en/cli/what-is-bp\n",
	} {
		assert.Contains(t, stdout, want)
	}

	code, stdout, _ = run(t, map[string]string{"LC_ALL": "fr_FR.UTF-8"}, "version", "--help")
	require.Equal(t, exitcode.OK, code)
	for _, want := range []string{
		"NOM :", "UTILISATION :", "OPTIONS GLOBALES :", "affiche l'aide", "(par défaut : 30s)",
		"https://docs.busypeople.app/fr/cli/what-is-bp\n",
	} {
		assert.Contains(t, stdout, want)
	}
}

func TestConfigPreferences(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.toml"), []byte("output = \"json\"\n"), 0o600))
	code, stdout, stderr := run(t, map[string]string{"BP_CONFIG_DIR": dir}, "version")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.True(t, json.Valid([]byte(stdout)), stdout)

	code, stdout, _ = run(t, map[string]string{"BP_CONFIG_DIR": dir}, "-n", "version")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "Version: ")

	for _, content := range []string{"output = \"yaml\"\n", "theme = \"blue\"\n"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600))
		// version runs on the defaults; other commands fail (see doctor's tests).
		code, stdout, stderr = run(t, map[string]string{"BP_CONFIG_DIR": dir}, "version")
		assert.Equal(t, exitcode.OK, code, content)
		assert.Empty(t, stderr, content)
		assert.Contains(t, stdout, "Version: ", content)
	}
}
