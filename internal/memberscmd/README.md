# memberscmd

What the `members` and `admins` subcommands of `bp pg`, `bp p` and `bp g` share: a subcommand taking `<owner> <member>...` that resolves the owner and every member first, then makes one change to each member and says so once (one message, one JSON array). Listing members stays in each command package: groups and projects answer different fields.

## Usage

```go
cmd := &cli.Command{Name: "add", Usage: loc.Get("Add members to a project"), ArgsUsage: loc.Get("<project> <member>...")}
memberscmd.Command(st, cmd, owner, addMember, func(p, m string) string { return loc.Get("%s added to %s", m, p) })
```

| Function / type | Does                                                                                                                                      |
|-----------------|-------------------------------------------------------------------------------------------------------------------------------------------|
| `Command`       | Sets the action and completion (owner, then members) of a subcommand; usages stay the caller's literals                                   |
| `Owner`         | A project group, a project or a group of members: its completion, and how to find its id and name; `After` runs once the changes are made |
| `Change`        | One change to one member: a typed call of the API                                                                                         |
| `Done`          | The message of a change, by owner and member name (email, else what the user wrote)                                                       |
| `NoContent`     | The error of an answer without a body                                                                                                     |

## Dependencies

[`app`](../app/README.md), [`complete`](../complete/README.md), [`refs`](../refs/README.md), the server's `pkg/api`.
