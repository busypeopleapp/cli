# skill

`bp skill`: installs the bp skill for coding agents (Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot, OpenCode, and the shared `.agents` folder), globally or for a directory, and lists, updates and removes the copies bp wrote.

## Usage

```go
commands := []app.CommandFunc{skill.Command}
```

```sh
bp skill add                      # the agents found, this directory; in a terminal, bp asks
bp skill add --global --agent claude
bp skill ls
bp skill update --all             # after upgrading bp
bp skill show --path --global
```

- **The skill:** `SKILL.md` (hand-written, in [`agentskill`](../../agentskill/README.md)) and `references/commands.md`, the reference of every command, written from the command tree of the running bp, in English whatever `--lang` (`app.State.Reference`). So it always matches the bp that wrote it, and `bp skill update` refreshes it after an upgrade.
- **Where:** each agent's folder of skills: `--global` under the home folder, else `--dir` (the current directory by default). `codex` and `agents` share `.agents/skills/bp`: one copy, its marker naming the agents it was installed for. `ls`, `update` and `remove` only count it for those.
- **Agents:** `--agent` (repeatable) picks them; without it, `add` takes the agents found (config folder in the home folder or command in `PATH`, plus the shared folder), and in interactive mode asks which agents (found ones checked) and where. `remove`, `update` and `show --path` take every agent.
- **Only bp's copies:** a marker (`.bp-skill.json`: bp version, agents) marks what bp wrote. `add` refuses a folder without it (exit 6) unless `--force`; `remove` refuses it when the agent is named, and skips it otherwise; `update` skips it.
- **Outdated copies:** `ls` marks copies of another version; `bp doctor` warns about them (`tools.skill`).

## Commands

| Command           | Alias     | Arguments, flags                                    | Does                                                                         |
|-------------------|-----------|-----------------------------------------------------|------------------------------------------------------------------------------|
| `bp skill`        | `sk`      |                                                     | The bp skill of coding agents                                                |
| `bp skill list`   | `ls`      | `--dir <path>`                                      | Agents, whether found, and the version of their global and directory copies  |
| `bp skill add`    | `install` | `--agent...` `--global` or `--dir <path>` `--force` | Installs the skill                                                           |
| `bp skill remove` | `rm`      | `--agent...` `--global` or `--dir <path>`           | Removes the copies bp wrote                                                  |
| `bp skill update` |           | `--agent...` `--global` or `--dir <path>` `--all`   | Rewrites the copies bp wrote for this version; `--all`: global and directory |
| `bp skill show`   |           | `--path` `--agent...` `--global` or `--dir <path>`  | Prints the skill, or with `--path` its folders                               |

`--agent` completes with the agents and their product names.

## Dependencies

[`agentskill`](../../agentskill/README.md), [`app`](../../app/README.md), [`complete`](../../complete/README.md), [`exitcode`](../../exitcode/README.md), [`tui`](../../tui/README.md), [`version`](../../version/README.md).

## Configuration

| Source                | Does                                      |
|-----------------------|-------------------------------------------|
| `HOME`, `USERPROFILE` | The home folder of the global copies      |
| `PATH`                | Where the agents' commands are looked for |
