# commands

The list of bp's commands. Each area of commands lives in its own package under `internal/commands/<area>` and exports a `Command` of type `app.CommandFunc`; `All` lists them, and `cmd/bp` hands that list to `app.Run`. Keeping the list here, and not in `app`, lets command packages import `app` without an import cycle.

## Usage

```go
code := app.Run(ctx, app.OS(), os.Args, commands.All()...)
```

| Function | Returns                                                 |
|----------|---------------------------------------------------------|
| `All`    | The `CommandFunc` of every command, in the help's order |

A new area adds its `Command` to `All` (see the `cli-command` skill).

## Dependencies

[`app`](../app/README.md), [`admin`](admin/README.md), [`alias`](alias/README.md), [`api`](api/README.md), [`auth`](auth/README.md), [`calendar`](calendar/README.md), [`calls`](calls/README.md), [`chat`](chat/README.md), [`chats`](chats/README.md), [`config`](config/README.md), [`docs`](docs/README.md), [`doctor`](doctor/README.md), [`licences`](licences/README.md), [`me`](me/README.md), [`members`](members/README.md), [`e2ee`](e2ee/README.md), [`events`](events/README.md), [`files`](files/README.md), [`forms`](forms/README.md), [`groups`](groups/README.md), [`guests`](guests/README.md), [`home`](home/README.md), [`integrations`](integrations/README.md), [`messages`](messages/README.md), [`notifications`](notifications/README.md), [`open`](open/README.md), [`poll`](poll/README.md), [`presence`](presence/README.md), [`reminders`](reminders/README.md), [`search`](search/README.md), [`planning`](planning/README.md), [`projectgroups`](projectgroups/README.md), [`projects`](projects/README.md), [`skill`](skill/README.md), [`tasks`](tasks/README.md), [`workspace`](workspace/README.md).
