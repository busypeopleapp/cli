# tasks

`bp tasks` (`bp t`): the tasks of the projects, listed, searched, shown, created, changed, done, closed, archived, moved and deleted, with their comments and linked pages. A task is named by its number in the workspace, `#` optional (`#124`, `124`), and resolved by [`refs`](../../refs/README.md); commands about a project's tasks take `--project`, else the `default-project` preference.

## Usage

```go
commands := []app.CommandFunc{tasks.Command}
```

```sh
bp t ls --project store --assignee me --status Doing --label priority::high
bp t ls --sprint current --due-before +1w -c --sort due_date
bp t mine --current-sprint
bp t search logo --open
bp t show 124
bp t create Fix the cart --project store -s Doing -a me -l P::high --due friday -F notes.md
bp t create Pay --parent 124 -e
bp t edit 124 -a none --add-label size::high --rm-label P::high
bp t edit 124 -e
bp t batch 124 125 126 --sprint current --milestone "M1 auth"
bp t done 124 125 --with-sub-tasks
bp t mv 124 --before 130
bp t rm 124 --yes
bp t show 124 --comments
bp t cm 124 -b "Looks **good**."
bp t cm 124 --reply-to 1.2 -e
bp t c ls 124
bp t c edit 124 1.2 -b "Fixed."
bp t c react 124 1.1 🎉
bp t pages ls 124
bp t pages link 124 Specs/roadmap   # a page by path or id
```

- **Lists** (`ls`, `mine`, `search`) take `--limit` (`-L`), `--all`, and for `ls` `--sort` (`created`, `name`, `assignee`, `due_date`, `done_at`, `position`) and `--desc`. The status column says `done`, `closed` or `archived` for those tasks. `ls` filters as the API does: a repeated flag matches one of its values, but every `--label` must be there; `none` (or `todo` for `--status`) asks for tasks without one, alone or together with other values; `--labels` takes the API's label expression. Days (`--due`, `--due-before`, `--due-after`) are read by `when` and are inclusive. `mine` and `search` filter `--project` themselves, reading every page.
- **Show** prints a Markdown card: the fields, the description (the latest version of its document, in Markdown), the first 50 sub-tasks and the pages with a to-do linked to the task. Glamour renders it in interactive mode, with the pictures of the workspace's files drawn in the terminal (`output.Printer.MarkdownPictures`, `refs.Resolver.Picture`), as are those of `c ls`; plain mode prints the Markdown; JSON is the task with `description`, `sub_tasks` and, with `--comments`, `comments`. A card taller than the terminal opens in glow, where `e` opens the editor on the description and saves it as a new version on the one it read (as `update -e`), then shows the card again (`output.Printer.EditableMarkdown`); an error, such as a description saved meanwhile, shows in glow's status bar.
- **Fields**: one assignee (`none` for nobody), a status (`todo` for none), a milestone and a sprint (`none`), labels (`--label` replaces them, `none` removes them; `--add-label`, `--rm-label`), a due day (`none`). `create`, `update`, `batch` and `move` send only the fields given: the routes read null as "remove".
- **Descriptions** come from `--body`, `--body-file` (`-` for stdin) or the editor (`-e`), in Markdown ([`richtext`](../../richtext/README.md)). `update` writes them as a new version of the description document, based on the version it read; the editor left as it was changes nothing.
- **Forms:** `create` without a name opens a form in interactive mode (`app.State.Args`): the project when none is known, the name, the description, and the status and assignee no flag gave. Plain and JSON modes need the name.
- **Batch** sets the assignee, due day, milestone or sprint of many tasks, in one call per project (50 tasks a call). The API's batch has no status nor labels: `update` changes those.
- **Move** places a task right after (`--after`) or before (`--before`) another, in that task's column or among its siblings, on top without them; `--status` changes its column, `--parent` its parent (`none` for a task of its own). `--before` reads the column's order to find the task to put it after.
- **Delete** asks first in interactive mode, `--yes` in plain and JSON modes; its sub-tasks go with it.
- **Comments** come in threads, oldest first. A comment is named by its place, as `c ls` prints it (`1.2`: the second comment of the first thread; `1` is the first one), or by its id; they complete with their first line. A thread opened on a change (completion, a move to another status...) says so. `ls` and `show --comments` print Markdown; JSON is the threads as the API gives them. A comment is written in Markdown from `--body`, `--body-file` or the editor, which opens by itself in interactive mode when none is given. Comments are read in Markdown (`markdown=true` of the thread lists), and `c edit` opens the editor on it.
- **Pages** linked to a task are named by their id until `bp docs` exists; `unlink` completes the linked ones.

## Commands

| Command                          | Alias      | Arguments, flags                                                                                                                                                                      | Does                                                    |
|----------------------------------|------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|---------------------------------------------------------|
| `bp tasks`                       | `t`        |                                                                                                                                                                                       | The tasks                                               |
| `bp t list`                      | `ls`       | `--project` `--assignee` `--status` `--milestone` `--sprint` `--label` `--labels` `--due-before` `--due-after` `--parent` `--top-level` `--completed` (`-c`) `--archived`, list flags | Tasks of a project: number, name, status, assignee, due |
| `bp t mine`                      |            | `--project` `--due-before` `--current-sprint`, list flags                                                                                                                             | My open tasks across projects, overdue first            |
| `bp t search`                    |            | `<words...>` `--project` `--open`, list flags                                                                                                                                         | Tasks of every project by name and description          |
| `bp t show`                      | `view`     | `<task>` `--comments` (`-c`) `--web` (`-W`, the web page)                                                                                                                             | The task's card                                         |
| `bp t create`                    | `new`      | `[name...]` `--project` `--parent` `--assignee` `--status` `--milestone` `--sprint` `--label` `--due` `--body`/`--body-file`/`--editor`                                               | Creates a task, or a sub-task                           |
| `bp t update`                    | `edit`     | `<task>` `--name` the fields' flags `--add-label` `--rm-label` `--body`/`--body-file`/`--editor`                                                                                      | Changes its fields or description                       |
| `bp t batch`                     |            | `<task...>` `--assignee` `--due` `--milestone` `--sprint`                                                                                                                             | Changes many tasks at once                              |
| `bp t done`, `undone`            | `complete` | `<task...>` `--with-sub-tasks` (`done`)                                                                                                                                               | Completion                                              |
| `bp t close`, `reopen`           |            | `<task...>` `--with-sub-tasks` (`close`)                                                                                                                                              | Done without being completed, or open again             |
| `bp t archive`, `unarchive`      |            | `<task...>`                                                                                                                                                                           | Archive                                                 |
| `bp t move`                      | `mv`       | `<task>` `--after` `--before` `--status` `--parent`                                                                                                                                   | Its place, column or parent                             |
| `bp t delete`                    | `rm`       | `<task>`                                                                                                                                                                              | Deletes it with its sub-tasks, after a confirmation     |
| `bp t comment`                   | `cm`       | `<task>` `--reply-to` (`-r`) `--body`/`--body-file`/`--editor`                                                                                                                        | Comments, or replies in a thread                        |
| `bp t comments list`             | `c ls`     | `<task>`                                                                                                                                                                              | Its comment threads                                     |
| `bp t comments edit`             |            | `<task>` `<comment>` `--body`/`--body-file`/`--editor`                                                                                                                                | Changes a comment                                       |
| `bp t comments delete`           | `rm`       | `<task>` `<comment>`                                                                                                                                                                  | Deletes a comment, after a confirmation                 |
| `bp t comments react`, `unreact` |            | `<task>` `<comment>` `<emoji>`                                                                                                                                                        | Adds or takes back a reaction                           |
| `bp t pages list`                | `ls`       | `<task>`                                                                                                                                                                              | The pages linked to it: id, name, updated               |
| `bp t pages link`, `unlink`      |            | `<task>` `<page...>`                                                                                                                                                                  | Links or unlinks pages                                  |

Tasks complete with the user's open tasks; `--project` with slugs; `--assignee` with `me` and emails; `--status`, `--milestone`, `--sprint` and the labels with those of `--project`, or of the task given first (`refs.TaskArg`).

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`kanban`](../../kanban/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`richtext`](../../richtext/README.md), [`session`](../../session/README.md), [`when`](../../when/README.md), the server's `pkg/api`.
