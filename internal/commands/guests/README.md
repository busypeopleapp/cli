# guests

`bp guests`: the people from outside the workspace its members invited to pages and calls, for its admins, whoever invited them. `bp d guests` ([`docs`](../docs/README.md)) and `bp calls guests` ([`calls`](../calls/README.md)) invite them, and manage those of one page or call.

## Usage

```go
commands := []app.CommandFunc{guests.Command}
```

```sh
bp guests ls --state pending
bp --yes guests revoke client@example.org
```

## Commands

| Command            | Alias | Arguments, flags                                                   | Does                                                    |
|--------------------|-------|--------------------------------------------------------------------|---------------------------------------------------------|
| `bp guests list`   | `ls`  | `--state pending\|accepted\|expired\|revoked` `--limit/-L` `--all` | Id, email, name, what it opens, state, when and by whom |
| `bp guests revoke` | `rm`  | `<guest>...`                                                       | Revokes invitations, after a confirmation or `--yes`    |

- **One line an invitation:** a guest invited to two pages has two. `revoke` takes an email, for all the invitations of the guest that still work (pending or accepted), or the id of one. All are found before the first is revoked.
- **View:** in the interactive mode, `ls` is a view: Enter shows an invitation, `d` revokes it, when it still works.
- **Private events** keep their title: the call shows as the one of an event.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md) for the dates, [`exitcode`](../../exitcode/README.md), [`i18n`](../../i18n/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`tui`](../../tui/README.md), the server's `pkg/api`.
