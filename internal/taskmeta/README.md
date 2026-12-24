# taskmeta

The task statuses and label categories of a project group or of a project: the `statuses` (`st`) and `labels` (`lb`) subcommands that `bp pg` and `bp p` share. The owner (group or project) is their first argument; the rest is the same for both, on the API routes of each. `bp d labels` uses the same `labels` commands for the workspace's page label categories, which have no owner argument (`PagesOwner`).

## Usage

```go
Commands: []*cli.Command{
	taskmeta.StatusesCommand(st, taskmeta.GroupOwner(st)),
	taskmeta.LabelsCommand(st, taskmeta.GroupOwner(st)),
}
```

| Function / type                       | Does                                                                                                                      |
|---------------------------------------|---------------------------------------------------------------------------------------------------------------------------|
| `StatusesCommand`                     | `statuses` (`st`): `ls`, `add`, `update`, `rm` of the owner's task statuses                                               |
| `LabelsCommand`                       | `labels` (`lb`): `ls`, `add`, `update`, `rm` of its label categories, and `values` (`v`) `add`, `update`, `rm`            |
| `Owner`, `GroupOwner`, `ProjectOwner` | What they belong to: a project group or a project, by slug or id, and its completion                                      |
| `PagesOwner`                          | The workspace's pages: labels only (`/documents/labels`), no owner argument, "page" in the messages                       |
| `Store`, `LabelStore`                 | The typed calls of one owner's routes (`/project-groups/{id}/...` or `/projects/{id}/...`); `LabelStore` its labels alone |

- **Statuses:** a task with no status is to do. `--from-todo` lets a task with no status move to a status; `--after` (repeatable, by name or id) lists the statuses a task may come from, and replaces the whole list on `update`. `--color` takes `#rrggbb`, empty for none. The API has no kind or position for statuses.
- **Labels:** a category has `--short` (1 to 5 characters), `--color`, `--description`, `--multiple` (several values per task) and `--priority` (0 to 5); `add <owner> <name> [value...]` creates its values too. Values take `--name`, `--short`, `--color`, `--description`, and `--position` on `update`.
- **Names:** statuses, categories (by name or short name) and values are named by name (case ignored) or id; a name several share is a usage error listing their ids.
- **Form:** run without arguments in interactive mode, `add` of statuses and labels opens a form (`app.State.Args`): the group or project (not for the pages), and the name. With its arguments, or in plain and JSON modes, nothing is asked.
- **Delete** asks first in interactive mode (`app.State.Confirm`), and needs `--yes` in plain and JSON modes.
- `ls` shows each one's scope: `group` or `project` (a project's lists include its group's).

## Dependencies

[`app`](../app/README.md), [`complete`](../complete/README.md), [`refs`](../refs/README.md), [`session`](../session/README.md), the server's `pkg/api`.
