# chat

`bp chat` (`bp c`): the full-screen chat client, on the chat given or the latest active. The view is [`chatview`](../../chatview/README.md); its scriptable counterparts are [`bp messages`](../messages/README.md) and [`bp chats`](../chats/README.md).

## Usage

```go
commands := []app.CommandFunc{chat.Command}
```

```sh
bp chat            # the latest active chat
bp c general
bp c 124           # the topic of the task 124
```

| Command   | Alias  | Arguments and flags | Does                         |
|-----------|--------|---------------------|------------------------------|
| `bp chat` | `bp c` | `[chat]`            | Opens the full-screen client |

It needs a terminal: in plain and JSON modes, it is a usage error that names the commands for scripts. The passphrase of the encryption keys, if they have one, is asked for before the view starts.

## Dependencies

[`app`](../../app/README.md), [`chatview`](../../chatview/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md), [`refs`](../../refs/README.md), [`tui`](../../tui/README.md).
