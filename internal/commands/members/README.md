# members

`bp members` (`bp mb`): who is in the workspace, and for its admins inviting, changing and removing them. Everything but `list` and `show` is for the admins: the server refuses the others.

## Usage

```go
commands := []app.CommandFunc{members.Command}
```

```sh
bp mb ls --role admin
bp mb ls ada --status invited
bp mb invite "Ada Lovelace <ada@example.com>" "Bob Martin <bob@example.com>" --group Design --project store
bp mb update ada@example.com --position "Lead designer"
bp mb admin grant ada@example.com
bp --yes mb rm bob@example.com
bp mb picture set ada@example.com ada.png
```

## Commands

| Command                             | Alias     | Arguments, flags                                                                                                                              | Does                                                     |
|-------------------------------------|-----------|-----------------------------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------|
| `bp members list`                   | `ls`      | `[search]` `--role admin\|member` `--status active\|invited\|disabled` `--group/-g` `--bots` `--sort name\|joined\|role` `--limit/-L` `--all` | Email, name, role, position, status, since               |
| `bp members show`                   |           | `<member>`                                                                                                                                    | Their details, and their picture in the interactive mode |
| `bp members invite`                 | `add`     | `<email>...` `--first-name` `--last-name` `--position` `--role` `--group/-g` `--project/-p` `--locale`                                        | Invites people, or adds those who have an account        |
| `bp members update`                 | `edit`    | `<member>` `--first-name` `--last-name` `--middle-name` `--nickname` `--title` `--position`                                                   | Changes what is given                                    |
| `bp members remove`                 | `rm`      | `<member>...`                                                                                                                                 | Removes them, after a confirmation or `--yes`            |
| `bp members admin grant` / `revoke` |           | `<member>...`                                                                                                                                 | Makes them admins of the workspace, or takes it back     |
| `bp members resend`                 |           | `<member>...`                                                                                                                                 | Sends their invitation again                             |
| `bp members sign-out`               |           | `<member>...`                                                                                                                                 | Ends their sessions, after a confirmation or `--yes`     |
| `bp members picture set`            | `pic set` | `<member> <file>`                                                                                                                             | Sets their picture; `-` reads it from stdin              |
| `bp members picture remove`         | `pic rm`  | `<member>...`                                                                                                                                 | Removes it, after a confirmation or `--yes`              |

- **View:** in the interactive mode, `ls` is a view: Enter shows a member, `e` changes them, `a` makes them an admin or takes it back, `i` sends their invitation again, `x` signs them out, `d` removes them. The keys that don't apply to a member (removing an admin, inviting again someone who signed in) are off.
- **Filters:** the API searches, sorts, and filters the admins and the bots. bp filters the group, the status and `--role member` itself, reading pages until there are enough.
- **Names:** the server needs a first and a last name to invite someone. `"Ada Lovelace <ada@example.com>"` gives both, the first word being the first name; `--first-name` and `--last-name` do for one person. The interactive mode asks for the missing ones.
- **Links:** when the instance sends no mail, `invite` and `resend` show the link to give on stderr, even with `--quiet`, and have it as `activation_link` in the JSON modes. The view shows them once it closes.
- **Several members** are all found before anything changes. When a change fails, those already made are said.
- **Disabling an account** is not here: accounts belong to the instance, and only its admins disable them.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`i18n`](../../i18n/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), [`upload`](../../upload/README.md), the server's `pkg/api`.
