package doctor_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/doctor"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

type check struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Hint   string `json:"hint"`
}

// run runs bp doctor --json and returns its exit code and checks by id.
func run(t *testing.T, env map[string]string, args ...string) (int, map[string]check, string) {
	t.Helper()
	return runSystem(t, testhelpers.System{}, env, args...)
}

// runSystem is run with a system.
func runSystem(
	t *testing.T,
	sys testhelpers.System,
	env map[string]string,
	args ...string,
) (int, map[string]check, string) {
	t.Helper()
	code, stdout, stderr := testhelpers.RunSystem(
		t,
		sys,
		env,
		[]app.CommandFunc{doctor.Command},
		append(args, "doctor", "--json")...)
	var checks []check
	require.NoError(t, json.Unmarshal([]byte(stdout), &checks), stdout)
	byID := map[string]check{}
	for _, c := range checks {
		byID[c.ID] = c
	}
	return code, byID, stderr
}

// healthy returns an environment where every check passes: a home whose
// zsh loads the completion, an editor that exists.
func healthy(t *testing.T) map[string]string {
	t.Helper()
	home := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(home, ".zshrc"), []byte("source <(bp completion zsh)\n"), 0o600))
	config := filepath.Join(t.TempDir(), "busypeople")
	require.NoError(t, os.Mkdir(config, 0o700))
	return map[string]string{
		"HOME": home, "SHELL": "/bin/zsh", "EDITOR": "go", "PATH": os.Getenv("PATH"), "BP_CONFIG_DIR": config,
	}
}

func TestHealthy(t *testing.T) {
	t.Parallel()
	code, checks, stderr := run(t, healthy(t))
	require.Equal(t, exitcode.OK, code, stderr)
	for _, id := range []string{
		"bp.version", "config.folder", "config.file", "cache.folder", "completion.shell",
		"terminal.output", "terminal.colors", "tools.editor", "tools.pager",
	} {
		assert.Equal(t, "ok", checks[id].Status, id)
	}
	assert.Contains(t, checks["completion.shell"].Detail, ".zshrc")
	assert.Equal(t, "the built-in pager", checks["tools.pager"].Detail)
	// Not a terminal: nothing to ask.
	assert.Equal(t, "skipped", checks["terminal.size"].Status)
	assert.Equal(t, "skipped", checks["terminal.images"].Status)
}

func TestBrokenConfig(t *testing.T) {
	t.Parallel()
	env := healthy(t)
	require.NoError(
		t,
		os.WriteFile(filepath.Join(env["BP_CONFIG_DIR"], "config.toml"), []byte("theme = \"blue\"\n"), 0o600),
	)
	code, checks, stderr := run(t, env)
	assert.Equal(t, exitcode.Failure, code)
	assert.Equal(t, "error", checks["config.file"].Status)
	assert.Contains(t, checks["config.file"].Detail, "blue")
	assert.Contains(t, stderr, "some checks failed")
}

func TestProblems(t *testing.T) {
	t.Parallel()
	env := healthy(t)
	env["EDITOR"] = "no-such-editor-for-bp"
	env["PAGER"] = "less -R"
	env["SHELL"] = "/bin/bash"
	if runtime.GOOS != "windows" {
		require.NoError(t, os.Chmod(env["BP_CONFIG_DIR"], 0o755))
	}
	_, checks, _ := run(t, env)
	assert.Equal(t, "error", checks["tools.editor"].Status)
	assert.Equal(t, "warning", checks["completion.shell"].Status)
	assert.Contains(t, checks["completion.shell"].Hint, "bp completion bash")
	if runtime.GOOS != "windows" {
		assert.Equal(t, "warning", checks["config.folder"].Status)
		assert.Contains(t, checks["config.folder"].Hint, "chmod 700")
	}
}

func TestCompletionShells(t *testing.T) {
	t.Parallel()
	env := healthy(t)
	env["SHELL"] = "/usr/bin/fish"
	_, checks, _ := run(t, env)
	assert.Equal(t, "warning", checks["completion.shell"].Status)

	dir := filepath.Join(env["HOME"], ".config", "fish", "completions")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bp.fish"), nil, 0o600))
	_, checks, _ = run(t, env)
	assert.Equal(t, "ok", checks["completion.shell"].Status)

	env["SHELL"] = "/usr/bin/pwsh"
	_, checks, _ = run(t, env)
	assert.Equal(t, "skipped", checks["completion.shell"].Status)
}

// TestCompletionPackages checks that the completion a package installs in
// the system's folders is found.
func TestCompletionPackages(t *testing.T) {
	t.Parallel()
	for shell, file := range map[string]string{
		"bash": "opt/homebrew/etc/bash_completion.d/bp",
		"fish": "opt/homebrew/share/fish/vendor_completions.d/bp.fish",
		"zsh":  "opt/homebrew/share/zsh/site-functions/_bp",
	} {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			env := healthy(t)
			// Not a program: zsh can't tell its fpath.
			env["SHELL"] = filepath.Join(t.TempDir(), shell)
			require.NoError(t, os.WriteFile(filepath.Join(env["HOME"], ".zshrc"), nil, 0o600))
			_, checks, _ := run(t, env)
			assert.Equal(t, "warning", checks["completion.shell"].Status)

			root := t.TempDir()
			path := filepath.Join(root, filepath.FromSlash(file))
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, nil, 0o600))
			_, checks, _ = runSystem(t, testhelpers.System{Root: root}, env)
			assert.Equal(t, "ok", checks["completion.shell"].Status)
			assert.Contains(t, checks["completion.shell"].Detail, path)
		})
	}
}

// testdata/zsh stands in for zsh: it prints the folders of FPATH.
func TestZshFpath(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("testdata/zsh is a shell script")
	}
	zsh, err := filepath.Abs(filepath.Join("testdata", "zsh"))
	require.NoError(t, err)
	installed, other := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(installed, "_bp"), nil, 0o600))

	for _, name := range []string{"zsh", "oh-my-zsh"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := healthy(t)
			env["SHELL"] = zsh
			require.NoError(t, os.WriteFile(filepath.Join(env["HOME"], ".zshrc"), nil, 0o600))
			if name == "oh-my-zsh" {
				env["ZSH"] = t.TempDir()
				require.NoError(t, os.WriteFile(filepath.Join(env["ZSH"], "oh-my-zsh.sh"), nil, 0o600))
			}

			env["FPATH"] = other
			_, checks, _ := run(t, env)
			assert.Equal(t, "warning", checks["completion.shell"].Status)
			assert.Contains(t, checks["completion.shell"].Hint, "bp completion zsh")

			env["FPATH"] = other + ":" + installed
			_, checks, _ = run(t, env)
			assert.Equal(t, "ok", checks["completion.shell"].Status)
			assert.Contains(t, checks["completion.shell"].Detail, filepath.Join(installed, "_bp"))
		})
	}
}

func TestNoImages(t *testing.T) {
	t.Parallel()
	_, checks, _ := run(t, healthy(t), "--no-images")
	assert.Equal(t, "skipped", checks["terminal.images"].Status)
	assert.Contains(t, checks["terminal.images"].Detail, "--no-images")
}

func TestOtherCommandsStop(t *testing.T) {
	t.Parallel()
	env := healthy(t)
	require.NoError(
		t,
		os.WriteFile(filepath.Join(env["BP_CONFIG_DIR"], "config.toml"), []byte("images = \"png\"\n"), 0o600),
	)
	other := func(*app.State) *cli.Command {
		return &cli.Command{Name: "other", Action: func(context.Context, *cli.Command) error { return nil }}
	}
	commands := []app.CommandFunc{doctor.Command, other}
	code, _, stderr := testhelpers.Run(t, env, commands, "other")
	assert.Equal(t, exitcode.Failure, code)
	assert.Contains(t, stderr, "images")

	// The shell loads the completion at every start: it never fails.
	for _, args := range [][]string{{"version"}, {"--version"}, {"completion", "zsh"}} {
		code, _, stderr = testhelpers.Run(t, env, commands, args...)
		assert.Equal(t, exitcode.OK, code, args)
		assert.Empty(t, stderr, args)
	}
}

func TestOhMyZsh(t *testing.T) {
	t.Parallel()
	env := healthy(t)
	home := env["HOME"]
	omz := filepath.Join(home, ".oh-my-zsh")
	require.NoError(t, os.MkdirAll(omz, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(omz, "oh-my-zsh.sh"), nil, 0o600))
	zshrc := "export ZSH=\"$HOME/.oh-my-zsh\"\nplugins=(\n  git # versions\n  docker\n)\nsource $ZSH/oh-my-zsh.sh\n"
	require.NoError(t, os.WriteFile(filepath.Join(home, ".zshrc"), []byte(zshrc), 0o600))

	_, checks, _ := run(t, env)
	plugin := filepath.Join(omz, "custom", "plugins", "bp")
	assert.Equal(t, "warning", checks["completion.shell"].Status)
	assert.Contains(t, checks["completion.shell"].Hint, "bp completion zsh > "+plugin+"/_bp")

	require.NoError(t, os.MkdirAll(plugin, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(plugin, "_bp"), nil, 0o600))
	_, checks, _ = run(t, env)
	assert.Equal(t, "warning", checks["completion.shell"].Status)
	assert.Contains(t, checks["completion.shell"].Detail, "plugins=(...)")

	zshrc = "export ZSH=\"$HOME/.oh-my-zsh\"\nplugins=(\n  git # versions\n  bp\n)\nsource $ZSH/oh-my-zsh.sh\n"
	require.NoError(t, os.WriteFile(filepath.Join(home, ".zshrc"), []byte(zshrc), 0o600))
	_, checks, _ = run(t, env)
	assert.Equal(t, "ok", checks["completion.shell"].Status)
	assert.Contains(t, checks["completion.shell"].Detail, plugin)
}

func TestSkill(t *testing.T) {
	t.Parallel()
	env := healthy(t)
	_, checks, _ := run(t, env)
	assert.Equal(t, "skipped", checks["tools.skill"].Status)
	assert.Contains(t, checks["tools.skill"].Hint, "bp skill add")

	folder := filepath.Join(env["HOME"], ".claude", "skills", "bp")
	require.NoError(t, os.MkdirAll(folder, 0o700))
	marker := filepath.Join(folder, ".bp-skill.json")
	require.NoError(t, os.WriteFile(marker, []byte(`{"version":"0.0.0","agents":["claude"]}`), 0o600))
	_, checks, _ = run(t, env)
	assert.Equal(t, "ok", checks["tools.skill"].Status)
	assert.Equal(t, "1 copy, up to date", checks["tools.skill"].Detail)

	require.NoError(t, os.WriteFile(marker, []byte(`{"version":"0.0.1","agents":["claude"]}`), 0o600))
	code, checks, _ := run(t, env)
	assert.Equal(t, exitcode.OK, code, "a warning keeps the exit code")
	assert.Equal(t, "warning", checks["tools.skill"].Status)
	assert.Equal(t, "written by another version of bp: "+folder, checks["tools.skill"].Detail)
	assert.Equal(t, "run bp skill update --all", checks["tools.skill"].Hint)
}
