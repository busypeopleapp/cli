# agentskill

The bp skill of coding agents: its files, the agents that read skills and their folders, and installing, finding and removing the copies bp wrote. `bp skill` and `bp doctor` use it.

## Usage

```go
files := agentskill.Files(reference)                          // SKILL.md and references/commands.md
a, ok := agentskill.FindAgent("claude")
folder := a.Folder(agentskill.Home(getenv), dir, global)      // ~/.claude/skills/bp or <dir>/.claude/skills/bp
err := agentskill.Install(folder, files, version.Full(), a.Name, force)
removed, err := agentskill.Remove(folder, a.Name)
copies := agentskill.Copies(home, dir)                        // what every folder holds
```

| Function / type                         | Does                                                                                                                                                |
|-----------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------|
| `Agent`, `Agents`, `FindAgent`, `Names` | The agents and their folders of skills, global (from the home folder) and per directory; the one table to change when an agent moves its folders    |
| `Agent.Folder`                          | The folder of the bp skill for an agent, global or in a directory                                                                                   |
| `Agent.Found`                           | Whether the agent is installed: its config folder in the home folder, or one of its commands in `PATH`; the shared `.agents` folder always is       |
| `Home`                                  | `$HOME`, else `%USERPROFILE%`                                                                                                                       |
| `Files`, `ReferencePath`, `Name`        | The skill's files: the embedded `skill/SKILL.md` (hand-written, English) and the command reference at `references/commands.md`                      |
| `Install`                               | Replaces the folder with the files and a marker (`.bp-skill.json`: bp version, agents); a folder without bp's marker is `ErrNotOurs`, unless forced |
| `Remove`                                | Takes an agent out of the marker, and removes the folder when none is left; several agents may share a folder (`codex` and `agents`)                |
| `Read`, `Marker`, `MarkerFile`          | The marker of a folder: nil without a folder, `ErrNotOurs` without a valid marker                                                                   |
| `Copies`, `Copy`                        | Every agent's folders, global then of a directory, with their marker                                                                                |

The folders were checked in 2026-12. The skill text is in [`skill/SKILL.md`](skill/SKILL.md); its recipes use bp's commands, and `bp api` only for what has none, so update it when they change.

## Dependencies

None.

## Configuration

| Variable              | Does                                   |
|-----------------------|----------------------------------------|
| `HOME`, `USERPROFILE` | The home folder of the global folders  |
| `PATH`                | Where `Agent.Found` looks for commands |
