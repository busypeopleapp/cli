# bp skill (sk)

Install the bp skill for coding agents (Claude Code, Codex, Cursor...)

```sh
bp skill [command [command options]]
```

The bp skill teaches a coding agent to use bp: run without prompts, check the session, ask before changing anything, call the API. Its command reference is written from this bp, so update it with bp skill update after upgrading bp. It goes in each agent's folder of skills, for every directory (--global) or for one (--dir, the current one by default). bp only updates and removes the copies it wrote.

## bp skill list (ls)

List the coding agents and where the bp skill is installed for each

```sh
bp skill list [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--dir <directory>` | for this directory (the current one by default) |

## bp skill add (install)

Install the bp skill for coding agents

```sh
bp skill add [options]
```

Without --agent, installs it for the agents found on this computer (and the shared .agents folder); in a terminal, bp asks which agents and where. A folder of the skill bp didn't write is left alone, unless --force.

**Flags**

| Flag | Does |
|---|---|
| `--agent <agent>` | the coding agent (claude, codex, cursor, gemini, copilot, opencode, agents), repeatable |
| `--global` | for every directory, in the home folder |
| `--dir <directory>` | for this directory (the current one by default) |
| `--force` | replace a folder of the skill bp didn't write |

## bp skill remove (rm)

Remove the bp skill bp installed

```sh
bp skill remove [options]
```

Without --agent, removes it for every agent. Only the copies bp wrote are removed; a folder several agents share stays until the last of them is removed.

**Flags**

| Flag | Does |
|---|---|
| `--agent <agent>` | the coding agent (claude, codex, cursor, gemini, copilot, opencode, agents), repeatable |
| `--global` | for every directory, in the home folder |
| `--dir <directory>` | for this directory (the current one by default) |

## bp skill update

Rewrite the installed bp skill for this version of bp

```sh
bp skill update [options]
```

Rewrites the copies bp wrote, for the agents given (every agent by default), globally or for a directory; --all does both.

**Flags**

| Flag | Does |
|---|---|
| `--agent <agent>` | the coding agent (claude, codex, cursor, gemini, copilot, opencode, agents), repeatable |
| `--global` | for every directory, in the home folder |
| `--dir <directory>` | for this directory (the current one by default) |
| `--all` | the global copies and those of the directory |

## bp skill show

Print the bp skill, or where it goes

```sh
bp skill show [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--path` | print the folders of the skill instead |
| `--agent <agent>` | the coding agent (claude, codex, cursor, gemini, copilot, opencode, agents), repeatable |
| `--global` | for every directory, in the home folder |
| `--dir <directory>` | for this directory (the current one by default) |

[All the commands and the global flags](README.md)
