# planning

`bp milestones` (`bp ms`) and `bp sprints` (`bp sp`): how a project's tasks are planned, by goal and by period. Both work in the project of `--project`, else the `default-project` preference (read by [`refs`](../../refs/README.md)); a milestone is named by its name (case ignored) or id, a sprint by its number or `current`.

## Usage

```go
commands := []app.CommandFunc{planning.Milestones, planning.Sprints}
```

```sh
bp config set default-project store
bp ms ls -c
bp ms create "M1 auth" --due 2026-12-31 --description - < notes.md
bp ms edit "M1 auth" --due none
bp ms done "M1 auth"
bp sp show
bp sp close --yes
```

- **Show** (`ms show`, `sp show`) gives the milestone or sprint and its first 20 tasks by due date, completed ones included, one line each (number, name, status, assignee, done); then the `bp t ls` command that lists them all. JSON adds `tasks`.
- **Due dates** are days (`when.DueDay`: `2026-12-31`, `tomorrow`, `+2w`), saved as their local midnight as the web app does; `--due none` removes one. `update` sends only the fields given: the generated body would send a due date not given as null, which removes it.
- **Descriptions** are pages: `create --description` takes Markdown (`-` reads stdin); changing one is for `bp docs`.
- **Form:** run without arguments in interactive mode, `ms create` opens a form (`app.State.Args`): the project when neither `--project` nor the preference gives one, name, due day and description. With its arguments, or in plain and JSON modes, nothing is asked.
- **Close** the current sprint: its open tasks move to the next sprint, which becomes current. Asked first in interactive mode, `--yes` in plain and JSON modes; so is `ms delete`, whose tasks stay without a milestone.
- **Sprints are off** in a project: `sp show` and `sp close` exit 4 and say how to turn them on; `sp ls` lists nothing.

## Commands

| Command                    | Alias  | Arguments, flags                                       | Does                                                        |
|----------------------------|--------|--------------------------------------------------------|-------------------------------------------------------------|
| `bp milestones`            | `ms`   |                                                        | The milestones                                              |
| `bp ms list`               | `ls`   | `--project` `--completed` (`-c`)                       | Open milestones by due date: name, due, tasks (completed)   |
| `bp ms show`               |        | `<milestone>` `--project`                              | The milestone and its tasks                                 |
| `bp ms create`             | `add`  | `<name>` `--project` `--due` `--description <md\|->`   | Creates one                                                 |
| `bp ms update`             | `edit` | `<milestone>` `--project` `--name` `--due <day\|none>` | Renames it, or changes its due date                         |
| `bp ms complete`, `reopen` | `done` | `<milestone>` `--project`                              | Completion; its tasks don't change                          |
| `bp ms delete`             | `rm`   | `<milestone>` `--project`                              | Deletes it, after a confirmation or `--yes`; its tasks stay |
| `bp sprints`               | `sp`   |                                                        | The sprints                                                 |
| `bp sp list`               | `ls`   | `--project` `--upcoming <0-52>` (3)                    | Sprints oldest first: number, days, done/tasks, state       |
| `bp sp show`               |        | `[sprint\|current]` `--project`                        | The sprint (the current one by default) and its tasks       |
| `bp sp close`              |        | `--project`                                            | Closes the current sprint, after a confirmation or `--yes`  |

`--project`, milestones and sprints complete with their slugs, names and numbers.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`when`](../../when/README.md), the server's `pkg/api`.
