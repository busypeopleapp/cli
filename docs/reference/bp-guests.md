# bp guests

List the guests of the workspace, and revoke them

```sh
bp guests [command [command options]]
```

Guests are people from outside the workspace, invited by email to a page or a call. This is for the admins of the workspace, whoever sent the invitation; bp d guests and bp calls guests invite them, and manage those of one page or call.

## bp guests list (ls)

List the guests, the last invited first

```sh
bp guests list [options]
```

One line for each invitation. In the interactive mode, a view: Enter shows an invitation, d revokes it.

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--state <state>` | only the invitations in this state: pending (not come in yet), accepted, expired or revoked |

## bp guests revoke (rm)

Revoke the invitations of guests

```sh
bp guests revoke <guest>...
```

An email revokes all the invitations of the guest that still work, an id only that one. Their links stop working at once.

[All the commands and the global flags](README.md)
