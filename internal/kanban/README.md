# kanban

The board of a project's tasks, as `bp p boards show` draws it: its columns, the moves the status graph allows, the tasks each column shows, and the interactive view that moves cards with keys. It follows the web app's board: the same columns, rules and requests.

## Usage

```go
cols := kanban.Columns(statuses, board.Statuses, board.IncludeTodo, board.IncludeCompleted, loc.Get("Todo"), loc.Get("Completed"))
view := kanban.New(ctx, env, store, kanban.Options{Title: title, Columns: cols, Statuses: statuses, People: names})
_, err := env.Run(ctx, view)
```

- **Columns:** Todo (open tasks without a status) first, the board's statuses in its order (every status in workflow order when it names none still in the project, see `OrderStatuses`), then Completed (completed tasks of every status, most recently completed first). Columns show open top-level tasks; boards never show closed tasks.
- **Moves** (`CanMove`): Todo and Completed take any task; a status column takes tasks from Todo when its status allows it (`from_todo`), and from the statuses it follows (`after_statuses`). A task out of Completed moves from its own status, and is reopened.
- **Saving:** a move to Completed completes the task (`PUT .../completed`, its open sub-tasks too when the user says so); any other move puts it right after the card above it (`PUT .../position`, `PositionBody`). `PositionBody` sends only the fields the move changes: the generated body would send the others as null, which the route reads as "no status" and "no parent".
- **The view** shows a move at once, undoes it when the server refuses it and reloads the two columns. Keys: the arrows (or `h`, `j`, `k`, `l`) select a card; Shift with them (or `H`, `J`, `K`, `L`) moves it to the next column, or up and down its own; `1` to `9` move it to that column; Enter shows its details; `m` shows `PageSize` more of the column; `r` reloads; `q` quits. The columns that fit the screen show, at least 26 cells wide each.

| Function / type                          | Does                                                                                              |
|------------------------------------------|---------------------------------------------------------------------------------------------------|
| `TodoColumn`, `CompletedColumn`          | The ids of the columns that are not statuses; the others are status ids                           |
| `Column`, `Columns`                      | A board's columns                                                                                 |
| `OrderStatuses`, `StatusesByID`          | Statuses in workflow order; indexed for `CanMove`                                                 |
| `CanMove`, `StatusColumn`                | Whether a card may move from a column to another; the column of a task's status                   |
| `Filters`, `FiltersOf`, `Filters.Params` | A board's filters, and the query of a column's tasks (`limit` and one more, to tell there's more) |
| `Move`, `PositionBody`                   | A card moved, and the body of its `PUT .../position`                                              |
| `LabelName`, `OpenSubTasks`              | `category::value` of a task's label; its open sub-tasks                                           |
| `Store`                                  | Loads a column's tasks and saves a move: the API for `bp p boards`, a fake in tests               |
| `View`, `New`, `Options`                 | The interactive board; `Tasks`, `Selected` and `Message` tell its state                           |
| `PageSize`                               | Tasks a column shows at first, and how many more `m` adds                                         |

**Tests** give the view keys through `Update` and run the commands it returns, with a `Store` in memory.

## Dependencies

[`paging`](../paging/README.md), [`tui`](../tui/README.md), the server's `pkg/api`, [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles) (help, keys), [Lip Gloss](https://github.com/charmbracelet/lipgloss).
