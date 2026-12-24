# projects

`bp projects` (`bp p`): the projects of the workspace, their members and admins, activity, boards and their kanban, task statuses and labels, pages to read first, calendar and its iCal feed. A project is named by its slug or id everywhere (resolved by [`refs`](../../refs/README.md)); members by `me`, email, id or a name only one member has.

## Usage

```go
commands := []app.CommandFunc{projects.Command}
```

```sh
bp p ls --mine
bp p create Store --group engineering --member bob@example.com --sprints --sprint-start-day monday --sprint-length 14 --sprint-begin 2026-01-05
bp p update store --milestones --description ""
bp p mv store none --dry-run
bp p act store --since 7d
bp p b show store my-work
bp p b create store "My work" --status Doing --assignee me --sprint current --completed --todo=false
bp p st inherit store on
bp p rf order store "How we work" Welcome
bp p cal store --from -7d --to +3w
```

- **List:** `--mine` (or `--favorites`) reads my projects, favorites first then the most recently active, not paged by the server; the full list takes `--group <group|none>`, `--archived hide|show|only` and `--search`.
- **Create and update** send only the flags given. The server makes the slug from the name (`update --slug` changes it); `--sprints` needs `--sprint-start-day`, `--sprint-length` and `--sprint-begin`. `create` takes `--group`, `--member...` and `--admin...`.
- **Form:** run without arguments in interactive mode, `create` opens a form (`app.State.Args`): name, description, group and who sees it; `boards create`: project, name and who sees it. With its arguments, or in plain and JSON modes, nothing is asked.
- **Delete** (workspace admins), `feed revoke`: asked first in interactive mode (`app.State.Confirm`), `--yes` in plain and JSON modes.
- **Move and inherit** ask the server for a dry run first and say what changes: who joins or leaves, label categories matched or copied, statuses copied or replaced and tasks back to to do. They ask before anyone or anything is lost; `--dry-run` only says. Label conflicts stop a move (exit 6).
- **Members and admins:** listed with where each membership comes from (`THROUGH`: project, group); `add` and `rm` through [`memberscmd`](../../memberscmd/README.md). The server refuses to remove what only the group gives.
- **Activity:** newest first, `--since` read by [`when`](../../when/README.md), `--subject`; the members' names come from the project's members.
- **Boards:** `show` opens the interactive kanban of [`kanban`](../../kanban/README.md) (move cards with keys), or lists the cards column by column in plain and JSON modes (`--limit` of each; JSON adds `column` to each task). Without a board, every open task of the project shows: Todo, every status, Completed. `create` and `update` send only the flags given; a list flag replaces the list, `none` empties it.
- **Read first:** `pin` takes page ids (page paths come with `bp docs`); `unpin` and `order` take pinned pages by name or id.
- **Calendar:** due dates of tasks and milestones and sprints, from today for 30 days by default (366 at most). `feed create` prints the secret URL on stdout, the only time the server gives it.
- **Statuses and labels:** the subcommands of [`taskmeta`](../../taskmeta/README.md), plus `statuses inherit`.

## Commands

| Command                                         | Alias          | Arguments, flags                                                                                                                                                                | Does                                                        |
|-------------------------------------------------|----------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|-------------------------------------------------------------|
| `bp projects`                                   | `p`            |                                                                                                                                                                                 | The projects                                                |
| `bp p list`                                     | `ls`           | `--mine` `--favorites` `--group <group\|none>` `--archived` `--search` `--limit`, `--all`                                                                                       | Slug, name, group, open tasks, members (favorite, archived) |
| `bp p show`                                     |                | `<project>` `--web` (`-W`, the web page)                                                                                                                                        | Its details, members, statuses, milestones and sprints      |
| `bp p create`                                   | `add`          | `<name>` `--group` `--member...` `--admin...` `--description` `--icon` `--private` `--milestones` `--sprints` `--sprint-start-day` `--sprint-length` `--sprint-begin`           | Creates a project                                           |
| `bp p update`                                   | `edit`         | `<project>` `--name` `--slug` and the flags of `create` but group and members                                                                                                   | Changes it                                                  |
| `bp p delete`                                   | `rm`           | `<project>`                                                                                                                                                                     | Deletes it, after a confirmation or `--yes`                 |
| `bp p archive`, `unarchive`                     |                | `<project>`                                                                                                                                                                     | Archives it (read-only), or brings it back                  |
| `bp p favorite`, `unfavorite`                   | `fav`, `unfav` | `<project>`                                                                                                                                                                     | My favorites                                                |
| `bp p move`                                     | `mv`           | `<project> <group\|none>` `--dry-run`                                                                                                                                           | Moves it to a group, or out of its group                    |
| `bp p members list`, `add`, `rm`                | `m`            | `<project> [member...]` `--admins` `--source project\|group` `--search`                                                                                                         | Members                                                     |
| `bp p admins add`, `rm`                         |                | `<project> <member>...`                                                                                                                                                         | Admins                                                      |
| `bp p activity`                                 | `act`          | `<project>` `--since` `--subject` `--limit`, `--all`                                                                                                                            | What happened, newest first                                 |
| `bp p boards`                                   | `b`            |                                                                                                                                                                                 | Boards of the project                                       |
| `bp p boards list`                              | `ls`           | `<project>`                                                                                                                                                                     | My boards and the shared ones: columns and filters          |
| `bp p boards show`                              |                | `<project> [board]` `--limit`, `--all`                                                                                                                                          | The kanban                                                  |
| `bp p boards create`, `update`                  | `add`, `edit`  | `<project> <name\|board>` `--shared` `--status...` `--todo` `--completed` `--archived` `--assignee...` `--milestone...` `--sprint...` `--labels` (`update`: `--name`, `--slug`) | Creates or changes a board                                  |
| `bp p boards delete`                            | `rm`           | `<project> <board>`                                                                                                                                                             | Deletes it, after a confirmation or `--yes`; its tasks stay |
| `bp p statuses ls`, `add`, `update`, `rm`       | `st`           | `<project> [status]` `--name` `--color` `--from-todo` `--after...`                                                                                                              | Task statuses ([`taskmeta`](../../taskmeta/README.md))      |
| `bp p statuses inherit`                         |                | `<project> <on\|off>` `--dry-run`                                                                                                                                               | Uses the group's statuses, or a copy of them as its own     |
| `bp p labels ...`, `bp p labels values ...`     | `lb`, `lb v`   | as `bp pg labels`                                                                                                                                                               | Label categories and values                                 |
| `bp p read-first list`, `pin`, `unpin`, `order` | `rf`           | `<project> [page...]`                                                                                                                                                           | Pages to read first                                         |
| `bp p calendar`                                 | `cal`          | `<project>` `--from` `--to`                                                                                                                                                     | Due dates and sprints                                       |
| `bp p feed show`, `create`, `revoke`            |                | `<project>`                                                                                                                                                                     | The iCal feed of its calendar                               |

Projects, groups (with `none`), boards, members, statuses, milestones, sprints, categories, values and pinned pages complete with their names (an id when a name has spaces).

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`exitcode`](../../exitcode/README.md), [`kanban`](../../kanban/README.md), [`memberscmd`](../../memberscmd/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`taskmeta`](../../taskmeta/README.md), [`when`](../../when/README.md), the server's `pkg/api`.
