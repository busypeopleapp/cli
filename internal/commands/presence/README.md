# presence

`bp presence`: who is there in the workspace, and my own status. [`bp chat`](../chat/README.md) shows the presence of the people of the direct chats.

## Usage

```go
commands := []app.CommandFunc{presence.Command}
```

```sh
bp presence get                    # everyone connected
bp presence get bob@example.com me
bp presence set dnd
```

| Command           | Arguments             | Does                                                                                                           |
|-------------------|-----------------------|----------------------------------------------------------------------------------------------------------------|
| `bp presence get` | `[member...]`         | The status of the members given, in their order; without one, everyone who is not offline, by status then name |
| `bp presence set` | `<online\|away\|dnd>` | Sets my status, in all my workspaces; asks for it in the interactive mode                                      |

- **Statuses:** `online`, `away`, `dnd` (do not disturb) and `offline`. Offline can't be set: it is having no app connected. Someone idle on all their devices is `away` too, `auto` in JSON.
- **Last seen** is shown for those offline.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md), [`refs`](../../refs/README.md), [`tui`](../../tui/README.md).
