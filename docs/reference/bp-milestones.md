# bp milestones (ms)

Manage the milestones of a project

```sh
bp milestones [command [command options]]
```

A milestone is a goal of the project that tasks work toward, with an optional due date. It is named by its name (case ignored) or id, in the project of --project or the default-project preference. Milestones must be turned on in the project (bp p update --milestones).

## bp milestones list (ls)

List the open milestones, by due date

```sh
bp milestones list [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |
| `--completed, -c` | shows the completed milestones too |

## bp milestones show

Show a milestone and its tasks

```sh
bp milestones show [options] <milestone>
```

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |

## bp milestones create (add)

Create a milestone

```sh
bp milestones create [options] <name>
```

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |
| `--due <day>` | its due day: 2026-12-31, tomorrow, friday, +2w...; none removes it |
| `--description <value>` | its description, in Markdown; - reads it from stdin |

## bp milestones update (edit)

Rename a milestone, or change its due date

```sh
bp milestones update [options] <milestone>
```

Only the flags given change; --due none removes the due date. Its description is a page: bp docs edits it.

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |
| `--name <name>` | its new name, unique in the project |
| `--due <day>` | its due day: 2026-12-31, tomorrow, friday, +2w...; none removes it |

## bp milestones complete (done)

Mark a milestone completed; its tasks don't change

```sh
bp milestones complete [options] <milestone>
```

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |

## bp milestones reopen

Reopen a completed milestone

```sh
bp milestones reopen [options] <milestone>
```

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |

## bp milestones delete (rm)

Delete a milestone; its tasks stay, without a milestone

```sh
bp milestones delete [options] <milestone>
```

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |

[All the commands and the global flags](README.md)
