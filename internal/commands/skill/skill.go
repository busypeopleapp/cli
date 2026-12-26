// Package skill is bp skill: the bp skill of coding agents (Claude Code,
// Codex, Cursor...), installed, listed, updated and removed in their
// folders of skills, globally or for a directory.
package skill

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"busypeople.tech/cli/internal/agentskill"
	"busypeople.tech/cli/internal/app"
	"busypeople.tech/cli/internal/complete"
	"busypeople.tech/cli/internal/exitcode"
	"busypeople.tech/cli/internal/tui"
	"busypeople.tech/cli/internal/version"
)

// Copy is a folder of the bp skill, in the JSON modes.
type Copy struct {
	Agent string `json:"agent"`
	// Scope is global or directory.
	Scope string `json:"scope"`
	Path  string `json:"path"`
	// Version is the bp that wrote it, empty when there is no copy.
	Version  string `json:"version,omitempty"`
	Outdated bool   `json:"outdated,omitempty"`
	// Foreign is a folder of the skill bp didn't write: bp leaves it.
	Foreign bool `json:"foreign,omitempty"`
}

// AgentCopies is an agent of bp skill ls, in the JSON modes.
type AgentCopies struct {
	Agent     string `json:"agent"`
	Label     string `json:"label"`
	Found     bool   `json:"found"`
	Global    Copy   `json:"global"`
	Directory Copy   `json:"directory"`
}

// Command returns bp skill.
func Command(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "skill",
		Aliases: []string{"sk"},
		Usage:   loc.Get("Install the bp skill for coding agents (Claude Code, Codex, Cursor...)"),
		Description: loc.Get(
			"The bp skill teaches a coding agent to use bp: run without prompts, check the session, ask before changing anything, call the API. Its command reference is written from this bp, so update it with bp skill update after upgrading bp. It goes in each agent's folder of skills, for every directory (--global) or for one (--dir, the current one by default). bp only updates and removes the copies it wrote.",
		),
		Commands: []*cli.Command{
			listCommand(st),
			addCommand(st),
			removeCommand(st),
			updateCommand(st),
			showCommand(st),
		},
	}
}

const (
	flagAgent  = "agent"
	flagGlobal = "global"
	flagDir    = "dir"
	flagForce  = "force"
	flagAll    = "all"
	flagPath   = "path"

	scopeGlobal    = "global"
	scopeDirectory = "directory"
)

func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return &cli.Command{
		Name:    "list",
		Aliases: []string{"ls"},
		Usage:   loc.Get("List the coding agents and where the bp skill is installed for each"),
		Flags:   []cli.Flag{dirFlag(st)},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			dir, err := directory(st, cmd)
			if err != nil {
				return err
			}
			home, path := agentskill.Home(st.Getenv), st.Getenv("PATH")
			copies := agentskill.Copies(home, dir)
			w := st.Printer.List(loc.Get("AGENT"), loc.Get("FOUND"), loc.Get("GLOBAL"), loc.Get("DIRECTORY"))
			for i, a := range agentskill.Agents() {
				row := AgentCopies{
					Agent: a.Name, Label: a.Label, Found: a.Found(home, path),
					Global: copyOf(copies[i]), Directory: copyOf(copies[len(copies)/2+i]),
				}
				found := loc.Get("no")
				if row.Found {
					found = loc.Get("yes")
				}
				err = w.Add(row, a.Name, found, describeCopy(st, row.Global), describeCopy(st, row.Directory))
				if err != nil {
					return err
				}
			}
			return w.Close(ctx)
		},
	}
}

func addCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    "add",
		Aliases: []string{"install"},
		Usage:   loc.Get("Install the bp skill for coding agents"),
		Description: loc.Get(
			"Without --agent, installs it for the agents found on this computer (and the shared .agents folder); in a terminal, bp asks which agents and where. A folder of the skill bp didn't write is left alone, unless --force.",
		),
		Flags: []cli.Flag{
			agentFlag(st),
			globalFlag(st),
			dirFlag(st),
			&cli.BoolFlag{Name: flagForce, Usage: loc.Get("replace a folder of the skill bp didn't write")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			agents, global, dir, err := chooseTargets(ctx, st, cmd)
			if err != nil {
				return err
			}
			files, err := skillFiles(st)
			if err != nil {
				return err
			}
			var done []Copy
			var lines []string
			for _, a := range agents {
				folder := a.Folder(agentskill.Home(st.Getenv), dir, global)
				err = agentskill.Install(folder, files, version.Full(), a.Name, cmd.Bool(flagForce))
				if errors.Is(err, agentskill.ErrNotOurs) {
					return exitcode.New(exitcode.Conflict, loc.Errorf(
						"%s holds a bp skill that bp didn't write: add --force to replace it", folder,
					))
				}
				if err != nil {
					return err
				}
				done = append(done, Copy{Agent: a.Name, Scope: scopeOf(global), Path: folder, Version: version.Full()})
				lines = append(lines, loc.Get("bp skill installed for %s in %s", a.Label, folder))
			}
			return st.Printer.Message(done, strings.Join(lines, "\n"))
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagAgent: completeAgents}})
}

func removeCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:    "remove",
		Aliases: []string{"rm"},
		Usage:   loc.Get("Remove the bp skill bp installed"),
		Description: loc.Get(
			"Without --agent, removes it for every agent. Only the copies bp wrote are removed; a folder several agents share stays until the last of them is removed.",
		),
		Flags: []cli.Flag{agentFlag(st), globalFlag(st), dirFlag(st)},
		Action: func(_ context.Context, cmd *cli.Command) error {
			agents, err := namedAgents(st, cmd)
			if err != nil {
				return err
			}
			named := len(agents) > 0
			if !named {
				agents = agentskill.Agents()
			}
			global := cmd.Bool(flagGlobal)
			dir, err := directory(st, cmd)
			if err != nil {
				return err
			}
			var done []Copy
			var lines []string
			for _, a := range agents {
				folder := a.Folder(agentskill.Home(st.Getenv), dir, global)
				removed, errRemove := agentskill.Remove(folder, a.Name)
				switch {
				case errors.Is(errRemove, agentskill.ErrNotOurs) && named:
					return exitcode.New(exitcode.Conflict, loc.Errorf(
						"%s holds a bp skill that bp didn't write: remove it yourself", folder,
					))
				case errors.Is(errRemove, agentskill.ErrNotOurs):
					continue
				case errRemove != nil:
					return errRemove
				case removed:
					done = append(done, Copy{Agent: a.Name, Scope: scopeOf(global), Path: folder})
					lines = append(lines, loc.Get("bp skill removed for %s from %s", a.Label, folder))
				}
			}
			if len(done) == 0 {
				return st.Printer.Message([]Copy{}, loc.Get("No bp skill to remove there."))
			}
			return st.Printer.Message(done, strings.Join(lines, "\n"))
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagAgent: completeAgents}})
}

func updateCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:  "update",
		Usage: loc.Get("Rewrite the installed bp skill for this version of bp"),
		Description: loc.Get(
			"Rewrites the copies bp wrote, for the agents given (every agent by default), globally or for a directory; --all does both.",
		),
		Flags: []cli.Flag{
			agentFlag(st),
			globalFlag(st),
			dirFlag(st),
			&cli.BoolFlag{Name: flagAll, Usage: loc.Get("the global copies and those of the directory")},
		},
		Action: func(_ context.Context, cmd *cli.Command) error {
			agents, err := namedAgents(st, cmd)
			if err != nil {
				return err
			}
			if len(agents) == 0 {
				agents = agentskill.Agents()
			}
			dir, err := directory(st, cmd)
			if err != nil {
				return err
			}
			scopes := []bool{cmd.Bool(flagGlobal)}
			if cmd.Bool(flagAll) {
				scopes = []bool{true, false}
			}
			files, err := skillFiles(st)
			if err != nil {
				return err
			}
			done, lines, err := update(st, agents, scopes, dir, files)
			if err != nil {
				return err
			}
			if len(done) == 0 {
				return st.Printer.Message(done, loc.Get("No bp skill to update there: install it with bp skill add."))
			}
			return st.Printer.Message(done, strings.Join(lines, "\n"))
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagAgent: completeAgents}})
}

func showCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:  "show",
		Usage: loc.Get("Print the bp skill, or where it goes"),
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: flagPath, Usage: loc.Get("print the folders of the skill instead")},
			agentFlag(st),
			globalFlag(st),
			dirFlag(st),
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Bool(flagPath) {
				return showPaths(ctx, st, cmd)
			}
			files, err := skillFiles(st)
			if err != nil {
				return err
			}
			var b strings.Builder
			b.WriteString(files["SKILL.md"])
			b.WriteString("\n---\n\n")
			b.WriteString(files[agentskill.ReferencePath])
			return st.Printer.Markdown(ctx, files, b.String())
		},
	}, complete.Spec{Flags: map[string]complete.Func{flagAgent: completeAgents}})
}

// update rewrites the copies bp wrote for agents, in scopes (global or
// not), once per folder.
func update(
	st *app.State,
	agents []agentskill.Agent,
	scopes []bool,
	dir string,
	files map[string]string,
) ([]Copy, []string, error) {
	done := []Copy{}
	var lines []string
	seen := map[string]bool{}
	for _, global := range scopes {
		for _, a := range agents {
			folder := a.Folder(agentskill.Home(st.Getenv), dir, global)
			m, err := agentskill.Read(folder)
			if seen[folder] || err != nil || m == nil || !m.For(a.Name) {
				continue
			}
			seen[folder] = true
			// Keep the agents of the marker; one without any gets a.
			agent := a.Name
			if len(m.Agents) > 0 {
				agent = m.Agents[0]
			}
			if err = agentskill.Install(folder, files, version.Full(), agent, false); err != nil {
				return nil, nil, err
			}
			done = append(done, Copy{Agent: a.Name, Scope: scopeOf(global), Path: folder, Version: version.Full()})
			lines = append(lines, st.Locale.Get("%s: from %s to %s", folder, m.Version, version.Full()))
		}
	}
	return done, lines, nil
}

// showPaths prints the folders of the skill for the agents given (every
// agent by default).
func showPaths(ctx context.Context, st *app.State, cmd *cli.Command) error {
	loc := st.Locale
	agents, err := namedAgents(st, cmd)
	if err != nil {
		return err
	}
	if len(agents) == 0 {
		agents = agentskill.Agents()
	}
	dir, err := directory(st, cmd)
	if err != nil {
		return err
	}
	global := cmd.Bool(flagGlobal)
	w := st.Printer.List(loc.Get("AGENT"), loc.Get("PATH"))
	for _, a := range agents {
		folder := a.Folder(agentskill.Home(st.Getenv), dir, global)
		if err = w.Add(Copy{Agent: a.Name, Scope: scopeOf(global), Path: folder}, a.Name, folder); err != nil {
			return err
		}
	}
	return w.Close(ctx)
}

// chooseTargets returns the agents and the place of bp skill add: the
// flags, else, in a terminal, what the user picks, else the agents found
// in the directory.
func chooseTargets(ctx context.Context, st *app.State, cmd *cli.Command) ([]agentskill.Agent, bool, string, error) {
	loc := st.Locale
	agents, err := namedAgents(st, cmd)
	if err != nil {
		return nil, false, "", err
	}
	dir, err := directory(st, cmd)
	if err != nil {
		return nil, false, "", err
	}
	global := cmd.Bool(flagGlobal)
	home, path := agentskill.Home(st.Getenv), st.Getenv("PATH")
	var found []string
	for _, a := range agentskill.Agents() {
		if a.Found(home, path) {
			found = append(found, a.Name)
		}
	}
	env, views := st.Printer.Views()
	if len(agents) == 0 && views {
		options := make([]tui.Option[string], 0, len(agentskill.Agents()))
		for _, a := range agentskill.Agents() {
			options = append(options, tui.Option[string]{Label: a.Label, Value: a.Name})
		}
		names, errPick := tui.PickMany(ctx, env, loc.Get("Install the bp skill for"), options, found)
		if errPick != nil {
			return nil, false, "", errPick
		}
		found = names
	}
	if len(agents) == 0 {
		for _, name := range found {
			a, _ := agentskill.FindAgent(name)
			agents = append(agents, a)
		}
	}
	if len(agents) == 0 {
		return nil, false, "", app.UsageError{Err: loc.Errorf("no agent chosen")}
	}
	if views && !cmd.IsSet(flagGlobal) && !cmd.IsSet(flagDir) {
		global, err = tui.Pick(ctx, env, loc.Get("Where?"), []tui.Option[bool]{
			{Label: loc.Get("In this directory (%s)", dir), Value: false},
			{Label: loc.Get("In every directory (global)"), Value: true},
		})
		if err != nil {
			return nil, false, "", err
		}
	}
	return agents, global, dir, nil
}

// namedAgents returns the agents of --agent, none when it isn't given.
func namedAgents(st *app.State, cmd *cli.Command) ([]agentskill.Agent, error) {
	var agents []agentskill.Agent
	for _, name := range cmd.StringSlice(flagAgent) {
		a, ok := agentskill.FindAgent(name)
		if !ok {
			return nil, app.UsageError{Err: st.Locale.Errorf(
				"no agent %s: pick one of %s", name, strings.Join(agentskill.Names(), ", "),
			)}
		}
		if !slices.ContainsFunc(agents, func(b agentskill.Agent) bool { return b.Name == a.Name }) {
			agents = append(agents, a)
		}
	}
	return agents, nil
}

// directory returns --dir, else the current directory; --global with
// --dir is a usage error.
func directory(st *app.State, cmd *cli.Command) (string, error) {
	if cmd.Bool(flagGlobal) && cmd.IsSet(flagDir) {
		return "", app.UsageError{Err: st.Locale.Errorf("--global and --dir don't go together: pick one")}
	}
	if dir := cmd.String(flagDir); dir != "" {
		return dir, nil
	}
	return os.Getwd()
}

// skillFiles returns the files of the skill, with the reference of this
// bp.
func skillFiles(st *app.State) (map[string]string, error) {
	reference, err := st.Reference()
	if err != nil {
		return nil, err
	}
	return agentskill.Files(reference), nil
}

func agentFlag(st *app.State) cli.Flag {
	return &cli.StringSliceFlag{
		Name: flagAgent,
		Usage: st.Locale.Get(
			"the coding `agent` (claude, codex, cursor, gemini, copilot, opencode, agents), repeatable",
		),
	}
}

func globalFlag(st *app.State) cli.Flag {
	return &cli.BoolFlag{Name: flagGlobal, Usage: st.Locale.Get("for every directory, in the home folder")}
}

func dirFlag(st *app.State) cli.Flag {
	return &cli.StringFlag{
		Name: flagDir, Usage: st.Locale.Get("for this `directory` (the current one by default)"), TakesFile: true,
	}
}

// copyOf returns c for the JSON modes. A copy written only for another
// agent that shares the folder is none for this one.
func copyOf(c agentskill.Copy) Copy {
	out := Copy{Agent: c.Agent.Name, Scope: scopeOf(c.Global), Path: c.Folder, Foreign: c.Err != nil}
	if c.Marker != nil && c.Marker.For(c.Agent.Name) {
		out.Version = c.Marker.Version
		out.Outdated = c.Marker.Version != version.Full()
	}
	return out
}

func describeCopy(st *app.State, c Copy) string {
	loc := st.Locale
	switch {
	case c.Foreign:
		return loc.Get("not bp's")
	case c.Version == "":
		return "-"
	case c.Outdated:
		return loc.Get("%s (outdated)", c.Version)
	default:
		return c.Version
	}
}

func scopeOf(global bool) string {
	if global {
		return scopeGlobal
	}
	return scopeDirectory
}

// completeAgents completes --agent with the agents and their product name.
func completeAgents(context.Context, *cli.Command) ([]complete.Value, error) {
	values := make([]complete.Value, 0, len(agentskill.Agents()))
	for _, a := range agentskill.Agents() {
		values = append(values, complete.Value{Value: a.Name, Description: a.Label})
	}
	return values, nil
}
