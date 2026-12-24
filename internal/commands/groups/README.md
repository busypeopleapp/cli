# groups

`bp groups` (`bp g`): the groups of members of the workspace, which get access to pages together and are mentioned at once. Everything but `list`, `show` and `members list` is for the admins: the server refuses the others. The groups of projects are [`projectgroups`](../projectgroups/README.md) (`bp pg`); the pages a group reads first are `bp d read-first --group`.

## Usage

```go
commands := []app.CommandFunc{groups.Command}
```

```sh
bp g ls
bp g create Design --description "Who draws" -m ada@example.com -m bob@example.com
bp g members add Design zoe@example.com
bp g update Design --name "Product design"
bp --yes g rm "Product design"
```

## Commands

| Command                    | Alias  | Arguments, flags                       | Does                                          |
|----------------------------|--------|----------------------------------------|-----------------------------------------------|
| `bp groups list`           | `ls`   | `[search]` `--limit/-L` `--all`        | Id, name, members, description                |
| `bp groups show`           |        | `<group>`                              | Its details and its members                   |
| `bp groups create`         | `add`  | `<name>` `--description` `--member/-m` | Makes a group, with its first members         |
| `bp groups update`         | `edit` | `<group>` `--name` `--description`     | Changes what is given                         |
| `bp groups remove`         | `rm`   | `<group>...`                           | Deletes them, after a confirmation or `--yes` |
| `bp groups members list`   | `ls`   | `<group>` `--limit/-L` `--all`         | Email, name, position, date added             |
| `bp groups members add`    |        | `<group> <member>...`                  | Adds members                                  |
| `bp groups members remove` | `rm`   | `<group> <member>...`                  | Removes members                               |

- **Views:** in the interactive mode, `ls` is a view: Enter shows a group, `m` opens its members, `n` makes a group, `e` changes one, `d` deletes one. The list of the members is a view too: `a` adds some, picked among the people of the workspace who aren't in it, `d` removes one.
- **Forms:** `create` without an argument asks for the name, the description and the first members; `update` without a flag asks for the name and the description.
- **Several groups** or members are all found before anything changes. When a change fails, those already made to groups are said.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`i18n`](../../i18n/README.md), [`memberscmd`](../../memberscmd/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`tui`](../../tui/README.md), the server's `pkg/api`.
