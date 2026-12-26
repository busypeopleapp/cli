package skill_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"busypeople.tech/cli/internal/agentskill"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/commands/skill"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/testhelpers"
)

//nolint:gochecknoglobals // The commands of every test.
var commands = []app.CommandFunc{skill.Command}

// fixture is a home where Claude Code is installed, nothing in PATH, and
// a directory.
type fixture struct {
	home, dir string
	env       map[string]string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	home := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(home, ".claude"), 0o700))
	return &fixture{home: home, dir: t.TempDir(), env: map[string]string{"HOME": home, "PATH": ""}}
}

func (f *fixture) run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return testhelpers.Run(t, f.env, commands, append([]string{"-n"}, args...)...)
}

func marker(t *testing.T, folder string) agentskill.Marker {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(folder, agentskill.MarkerFile))
	require.NoError(t, err)
	var m agentskill.Marker
	require.NoError(t, json.Unmarshal(data, &m))
	return m
}

func TestAdd(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	code, _, stderr := f.run(t, "--lang", "fr", "skill", "add", "--dir", f.dir)
	require.Equal(t, exitcode.OK, code, stderr)
	// The agents found: Claude Code, and the shared folder.
	claude := filepath.Join(f.dir, ".claude", "skills", "bp")
	assert.Contains(t, stderr, claude)
	assert.DirExists(t, filepath.Join(f.dir, ".agents", "skills", "bp"))
	assert.NoDirExists(t, filepath.Join(f.dir, ".cursor"))
	assert.Equal(t, agentskill.Marker{Version: "0.0.0", Agents: []string{"claude"}}, marker(t, claude))

	main, err := os.ReadFile(filepath.Join(claude, "SKILL.md"))
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(main), "---\nname: bp\ndescription: "))
	reference, err := os.ReadFile(filepath.Join(claude, "references", "commands.md"))
	require.NoError(t, err)
	// In English whatever --lang, from the command tree.
	assert.Contains(t, string(reference), "# bp command reference\n\nbp 0.0.0.")
	assert.Contains(t, string(reference), "## bp skill add (install)\n\nInstall the bp skill for coding agents\n")
	assert.Contains(t, string(reference), "| `--agent <agent>` | the coding agent (claude, codex")
	assert.NotContains(t, string(reference), "| `--help")
}

func TestAddShared(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	code, stdout, stderr := f.run(t, "--json", "skill", "add", "--global", "--agent", "codex", "--agent", "agents")
	require.Equal(t, exitcode.OK, code, stderr)
	shared := filepath.Join(f.home, ".agents", "skills", "bp")
	var copies []skill.Copy
	require.NoError(t, json.Unmarshal([]byte(stdout), &copies))
	assert.Equal(t, []skill.Copy{
		{Agent: "codex", Scope: "global", Path: shared, Version: "0.0.0"},
		{Agent: "agents", Scope: "global", Path: shared, Version: "0.0.0"},
	}, copies)
	assert.Equal(t, []string{"codex", "agents"}, marker(t, shared).Agents)

	// A shared folder stays until its last agent goes.
	code, _, _ = f.run(t, "skill", "rm", "--global", "--agent", "codex")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, []string{"agents"}, marker(t, shared).Agents)
	code, _, stderr = f.run(t, "skill", "remove", "--global")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stderr, "bp skill removed for Shared folder (.agents) from "+shared)
	assert.NoDirExists(t, shared)

	code, _, stderr = f.run(t, "skill", "rm", "--global")
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, "No bp skill to remove there.\n", stderr)
}

// TestSharedFolderOneAgent checks that a copy in the shared folder only
// counts for the agent it was installed for.
func TestSharedFolderOneAgent(t *testing.T) {
	t.Parallel()
	for agent, other := range map[string]string{"codex": "agents", "agents": "codex"} {
		t.Run(agent, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			code, _, stderr := f.run(t, "skill", "add", "--global", "--agent", agent)
			require.Equal(t, exitcode.OK, code, stderr)

			code, stdout, _ := f.run(t, "skill", "ls", "--dir", f.dir, "--json")
			require.Equal(t, exitcode.OK, code)
			var agents []skill.AgentCopies
			require.NoError(t, json.Unmarshal([]byte(stdout), &agents))
			versions := map[string]string{}
			for _, a := range agents {
				versions[a.Agent] = a.Global.Version
			}
			assert.Equal(t, "0.0.0", versions[agent])
			assert.Empty(t, versions[other])

			code, _, stderr = f.run(t, "skill", "update", "--global", "--agent", other)
			require.Equal(t, exitcode.OK, code)
			assert.Contains(t, stderr, "No bp skill to update there")

			code, stdout, _ = f.run(t, "skill", "update", "--global", "--json")
			require.Equal(t, exitcode.OK, code)
			var copies []skill.Copy
			require.NoError(t, json.Unmarshal([]byte(stdout), &copies))
			require.Len(t, copies, 1)
			assert.Equal(t, agent, copies[0].Agent)
			shared := filepath.Join(f.home, ".agents", "skills", "bp")
			assert.Equal(t, []string{agent}, marker(t, shared).Agents)
		})
	}
}

func TestForeignFolder(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	cursor := filepath.Join(f.dir, ".cursor", "skills", "bp")
	require.NoError(t, os.MkdirAll(cursor, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(cursor, "SKILL.md"), []byte("mine"), 0o600))

	code, _, stderr := f.run(t, "skill", "add", "--dir", f.dir, "--agent", "cursor")
	assert.Equal(t, exitcode.Conflict, code)
	assert.Contains(t, stderr, "add --force to replace it")
	code, _, _ = f.run(t, "skill", "rm", "--dir", f.dir, "--agent", "cursor")
	assert.Equal(t, exitcode.Conflict, code)
	// Without --agent, it is left alone.
	code, _, _ = f.run(t, "skill", "rm", "--dir", f.dir)
	assert.Equal(t, exitcode.OK, code)
	assert.FileExists(t, filepath.Join(cursor, "SKILL.md"))

	code, stdout, _ := f.run(t, "skill", "ls", "--dir", f.dir)
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "cursor\tno\t-\tnot bp's\n")

	code, _, stderr = f.run(t, "skill", "add", "--dir", f.dir, "--agent", "cursor", "--force")
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Equal(t, "0.0.0", marker(t, cursor).Version)
}

func TestListAndUpdate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	code, _, _ := f.run(t, "skill", "add", "--global", "--agent", "claude")
	require.Equal(t, exitcode.OK, code)
	code, _, _ = f.run(t, "skill", "add", "--dir", f.dir, "--agent", "gemini")
	require.Equal(t, exitcode.OK, code)
	// Written by an older bp.
	gemini := filepath.Join(f.dir, ".gemini", "skills", "bp")
	require.NoError(t, os.WriteFile(
		filepath.Join(gemini, agentskill.MarkerFile), []byte(`{"version":"0.0.1","agents":["gemini"]}`), 0o600,
	))

	code, stdout, _ := f.run(t, "skill", "ls", "--dir", f.dir)
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, strings.Join([]string{
		"AGENT\tFOUND\tGLOBAL\tDIRECTORY",
		"claude\tyes\t0.0.0\t-",
		"codex\tno\t-\t-",
		"cursor\tno\t-\t-",
		"gemini\tno\t-\t0.0.1 (outdated)",
		"copilot\tno\t-\t-",
		"opencode\tno\t-\t-",
		"agents\tyes\t-\t-",
		"",
	}, "\n"), stdout)

	code, stdout, _ = f.run(t, "skill", "ls", "--dir", f.dir, "--json")
	require.Equal(t, exitcode.OK, code)
	var agents []skill.AgentCopies
	require.NoError(t, json.Unmarshal([]byte(stdout), &agents))
	assert.Equal(t, skill.Copy{Agent: "gemini", Scope: "directory", Path: gemini, Version: "0.0.1", Outdated: true},
		agents[3].Directory)

	code, _, stderr := f.run(t, "skill", "update", "--all", "--dir", f.dir)
	require.Equal(t, exitcode.OK, code, stderr)
	assert.Contains(t, stderr, gemini+": from 0.0.1 to 0.0.0")
	assert.Contains(t, stderr, filepath.Join(f.home, ".claude", "skills", "bp")+": from 0.0.0 to 0.0.0")
	assert.Equal(t, agentskill.Marker{Version: "0.0.0", Agents: []string{"gemini"}}, marker(t, gemini))

	code, _, stderr = f.run(t, "skill", "update", "--dir", t.TempDir())
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stderr, "No bp skill to update there")
}

func TestShow(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	code, stdout, _ := f.run(t, "skill", "show")
	require.Equal(t, exitcode.OK, code)
	assert.True(t, strings.HasPrefix(stdout, "---\nname: bp\n"))
	assert.Contains(t, stdout, "\n---\n\n# bp command reference\n")

	code, stdout, _ = f.run(t, "skill", "show", "--path", "--agent", "copilot", "--agent", "opencode", "--dir", f.dir)
	require.Equal(t, exitcode.OK, code)
	assert.Equal(t, "AGENT\tPATH\ncopilot\t"+filepath.Join(f.dir, ".github", "skills", "bp")+
		"\nopencode\t"+filepath.Join(f.dir, ".opencode", "skills", "bp")+"\n", stdout)

	code, stdout, _ = f.run(t, "skill", "show", "--path", "--global", "--agent", "opencode")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, filepath.Join(f.home, ".config", "opencode", "skills", "bp"))
}

func TestUsageErrors(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	code, _, stderr := f.run(t, "skill", "add", "--agent", "vim", "--dir", f.dir)
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "no agent vim: pick one of claude, codex, cursor, gemini, copilot, opencode, agents")
	code, _, stderr = f.run(t, "skill", "add", "--global", "--dir", f.dir)
	assert.Equal(t, exitcode.Usage, code)
	assert.Contains(t, stderr, "--global and --dir don't go together")
}

func TestFound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	bin := t.TempDir()
	program := "opencode"
	if runtime.GOOS == "windows" {
		program += ".cmd"
	}
	require.NoError(t, os.WriteFile(filepath.Join(bin, program), []byte("#!/bin/sh\n"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "gemini"), []byte("not a program"), 0o600))
	f.env["PATH"] = bin
	code, stdout, _ := f.run(t, "skill", "ls", "--dir", f.dir)
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "opencode\tyes\t")
	assert.Contains(t, stdout, "gemini\tno\t")
	assert.Contains(t, stdout, "claude\tyes\t")
}

func TestCompletion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	code, stdout, _ := f.run(t, "skill", "add", "--agent", "--generate-shell-completion")
	require.Equal(t, exitcode.OK, code)
	assert.Contains(t, stdout, "claude:Claude Code\n")
	assert.Contains(t, stdout, "copilot:GitHub Copilot\n")
}
