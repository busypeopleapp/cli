// Package agentskill is the bp skill of coding agents: its files, the
// agents that read skills and their folders, and installing, finding and
// removing the copies bp wrote.
package agentskill

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

// sharedFolder is the folder of skills several agents read.
const sharedFolder = ".agents/skills"

// Agent is a coding agent that reads skills, and its folders of skills.
// The folders were checked in 2026-12; agents change them, so they are
// kept in this one table.
type Agent struct {
	// Name is the value of --agent.
	Name string
	// Label is the agent's product name.
	Label string
	// Global is the folder of its skills for every directory, from the
	// home folder.
	Global string
	// Dir is the folder of its skills in a directory.
	Dir string
	// config is its config folder, from the home folder; binaries its
	// commands. Either one found means the agent is installed.
	config   string
	binaries []string
}

// Agents returns the agents bp installs its skill for. agents, the
// shared folder some agents read, comes last.
func Agents() []Agent {
	return []Agent{
		{
			Name: "claude", Label: "Claude Code", Global: ".claude/skills", Dir: ".claude/skills",
			config: ".claude", binaries: []string{"claude"},
		},
		{
			Name: "codex", Label: "Codex CLI", Global: sharedFolder, Dir: sharedFolder,
			config: ".codex", binaries: []string{"codex"},
		},
		{
			Name: "cursor", Label: "Cursor", Global: ".cursor/skills", Dir: ".cursor/skills",
			config: ".cursor", binaries: []string{"cursor-agent", "cursor"},
		},
		{
			Name: "gemini", Label: "Gemini CLI", Global: ".gemini/skills", Dir: ".gemini/skills",
			config: ".gemini", binaries: []string{"gemini"},
		},
		{
			Name: "copilot", Label: "GitHub Copilot", Global: ".copilot/skills", Dir: ".github/skills",
			config: ".copilot", binaries: []string{"copilot"},
		},
		{
			Name: "opencode", Label: "OpenCode", Global: ".config/opencode/skills", Dir: ".opencode/skills",
			config: ".config/opencode", binaries: []string{"opencode"},
		},
		{Name: "agents", Label: "Shared folder (.agents)", Global: sharedFolder, Dir: sharedFolder},
	}
}

// FindAgent returns the agent named name.
func FindAgent(name string) (Agent, bool) {
	agents := Agents()
	i := slices.IndexFunc(agents, func(a Agent) bool { return a.Name == name })
	if i < 0 {
		return Agent{}, false
	}
	return agents[i], true
}

// Names returns the names of the agents, in the order of Agents.
func Names() []string {
	agents := Agents()
	names := make([]string, len(agents))
	for i, a := range agents {
		names[i] = a.Name
	}
	return names
}

// Folder returns the folder of the bp skill for a: under home when
// global, else under dir.
func (a Agent) Folder(home, dir string, global bool) string {
	if global {
		return filepath.Join(home, filepath.FromSlash(a.Global), Name)
	}
	return filepath.Join(dir, filepath.FromSlash(a.Dir), Name)
}

// Found tells whether a is installed: its config folder is in home, or
// one of its commands in path (a list of folders, as $PATH). The shared
// folder is always there.
func (a Agent) Found(home, path string) bool {
	if a.config == "" {
		return true
	}
	if info, err := os.Stat(filepath.Join(home, filepath.FromSlash(a.config))); err == nil && info.IsDir() {
		return true
	}
	for _, bin := range a.binaries {
		if inPath(bin, path) {
			return true
		}
	}
	return false
}

// Home returns the home folder from the environment: $HOME, else
// %USERPROFILE% on Windows.
func Home(getenv func(string) string) string {
	if home := getenv("HOME"); home != "" {
		return home
	}
	return getenv("USERPROFILE")
}

// inPath tells whether the command bin is in one of the folders of path.
func inPath(bin, path string) bool {
	names := []string{bin}
	if runtime.GOOS == "windows" {
		names = []string{bin + ".exe", bin + ".cmd"}
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		for _, name := range names {
			info, err := os.Stat(filepath.Join(dir, name))
			if err == nil && !info.IsDir() && (runtime.GOOS == "windows" || info.Mode()&0o111 != 0) {
				return true
			}
		}
	}
	return false
}
