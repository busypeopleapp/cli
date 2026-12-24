# projectgroups

`bp project-groups` (`bp pg`): the project groups of the workspace, their members and admins, and the task statuses and label categories their projects share. A group is named by its slug or id everywhere (resolved by [`refs`](../../refs/README.md)); members by `me`, email, id or a name only one member has.

## Usage

```go
commands := []app.CommandFunc{projectgroups.Command}
```

```sh
bp pg ls
bp pg create Engineering --private --icon cpu
bp pg update engineering --slug eng --description ""
bp pg m add engineering bob@example.com me
bp pg admins add engineering bob@example.com
bp pg st add engineering Review --after "in progress"
bp pg lb add engineering area backend frontend --multiple
bp --yes pg rm engineering
```

- **Create:** the server makes the slug from the name; `update --slug` changes it. Workspace admins create groups.
- **Form:** run without arguments in interactive mode, `create` opens a form (`app.State.Args`): name, description, Lucide icon and who sees it. With its arguments, or in plain and JSON modes, nothing is asked.
- **Update:** only the flags given are sent; an empty `--description` or `--icon` removes it. No flag is a usage error.
- **Delete** asks first in interactive mode (`app.State.Confirm`); in plain and JSON modes it needs `--yes`. Its projects stay, out of any group.
- **Members and admins:** `add` and `rm` take several members and resolve all of them before changing any. Granting the admin role makes the member a member first if needed; taking it back leaves them a member.
- **Statuses and labels:** the subcommands of [`taskmeta`](../../taskmeta/README.md), with the group as first argument.
- There is no `read-first`: the server has no "start here" page for project groups.

## Commands

| Command                                    | Alias        | Arguments, flags                                                                              | Does                                                                       |
|--------------------------------------------|--------------|-----------------------------------------------------------------------------------------------|----------------------------------------------------------------------------|
| `bp project-groups`                        | `pg`         |                                                                                               | The project groups                                                         |
| `bp pg list`                               | `ls`         | `--limit`, `--all`                                                                            | Slug, name, projects, members, my role, private                            |
| `bp pg show`                               |              | `<group>` `--web` (`-W`, the web page)                                                        | Its details and projects                                                   |
| `bp pg create`                             | `add`        | `<name>` `--description` `--icon` `--private`                                                 | Creates a group                                                            |
| `bp pg update`                             | `edit`       | `<group>` `--name` `--slug` `--description` `--icon` `--private`                              | Changes it                                                                 |
| `bp pg delete`                             | `rm`         | `<group>`                                                                                     | Deletes it, after a confirmation or `--yes`                                |
| `bp pg members list`                       | `m ls`       | `<group>` `--admins` `--search <words>` `--limit`, `--all`                                    | Email, name, admin, since                                                  |
| `bp pg members add`, `rm`                  | `m add`, ... | `<group> <member>...`                                                                         | Adds or removes members                                                    |
| `bp pg admins add`, `rm`                   |              | `<group> <member>...`                                                                         | Grants or takes back the admin role                                        |
| `bp pg statuses ls`, `add`, `update`, `rm` | `st`         | `<group> [<status>]` `--name` `--color` `--from-todo` `--after...`                            | The task statuses of its projects ([`taskmeta`](../../taskmeta/README.md)) |
| `bp pg labels ls`, `add`, `update`, `rm`   | `lb`         | `<group> [<category>]` `--name` `--short` `--color` `--description` `--multiple` `--priority` | Its label categories                                                       |
| `bp pg labels values add`, `update`, `rm`  | `lb v`       | `<group> <category> <value>` `--name` `--short` `--color` `--description` `--position`        | Their values                                                               |

Groups, members, statuses, categories and values complete with their names (an id when a name has spaces).

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`memberscmd`](../../memberscmd/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`taskmeta`](../../taskmeta/README.md), the server's `pkg/api`.
