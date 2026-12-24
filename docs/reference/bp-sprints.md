# bp sprints (sp)

Show and close the sprints of a project

```sh
bp sprints [command [command options]]
```

Sprints are periods of the same length, numbered from 1, that follow each other from the project's sprint settings (bp p update --sprints). A sprint is named by its number, or current, in the project of --project or the default-project preference.

## bp sprints list (ls)

List the sprints, oldest first, up to a few after the current one

```sh
bp sprints list [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |
| `--upcoming <value>` | how many sprints after the current one to show, up to 52 (default: 3) |

## bp sprints show

Show a sprint and its tasks; the current one by default

```sh
bp sprints show [options] [sprint|current]
```

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |

## bp sprints close

Close the current sprint: its open tasks move to the next one, which becomes current

```sh
bp sprints close [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |

[All the commands and the global flags](README.md)
