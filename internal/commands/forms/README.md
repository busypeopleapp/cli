# forms

`bp forms`: the forms that the buttons of bots' messages open, shown, submitted and canceled without being asked any answer. [`bp messages act`](../messages/README.md) opens them, and asks their questions on a terminal; so does [`bp chat`](../chat/README.md).

## Usage

```go
commands := []app.CommandFunc{forms.Command}
```

```sh
bp msg act general 42 1 --json                                    # opens the form of the first button, gives its id
bp forms show 0199f300-0000-7000-8000-000000000001 --json
bp forms submit 0199f300-0000-7000-8000-000000000001 send -F values.json --submission 0
echo '{"name": "Ada"}' | bp forms submit 0199f300-0000-7000-8000-000000000001 send -F -
bp forms cancel 0199f300-0000-7000-8000-000000000001
```

| Command           | Alias | Arguments and flags                                                    | Does                                          |
|-------------------|-------|------------------------------------------------------------------------|-----------------------------------------------|
| `bp forms show`   |       | `<form>`                                                               | Where the form is, its inputs and its buttons |
| `bp forms submit` |       | `<form> <button>`, `--values-file/-F`, `--submission`, `--wait` (70 s) | Checks and sends the values, and waits        |
| `bp forms cancel` |       | `<form>`                                                               | Ends the form without sending it              |

- **The values** are a JSON object by input id, from a file or stdin only: a command line stays in the shell's history. What is left out is empty.
- **Rules broken** by the values are found before sending; those only the server knows come from its answer. Either way: exit code 1, `{"fields": {"day": ["required"]}}` on stdout in the JSON modes, and a line for each input on stderr. The values are never written there.
- **Waiting:** the form still `waiting` after `--wait` is printed as it is, with exit code 0. bp never sends a form again by itself. `--submission` refuses to send (exit code 6) once the form moved on.
- **Refused by the server** (409, exit code 6), told by the type of its error: the form can no longer be sent (`ButtonOver`, `FormOver`), or the bot doesn't answer for now, or was removed from the channel, and the form stays open (`BotUnavailable`). For any other type the form is read again: the error says where it is now, or what the server says when it didn't move.
- **`confirm`** needs `--yes` where nothing can be asked. **`people_only`** is refused there (exit code 5), and asked on a terminal even with `--yes`: a guard against mistakes, not a security boundary, as `bp api` reaches the route.

## Dependencies

[`app`](../../app/README.md), [`botforms`](../../botforms/README.md), [`complete`](../../complete/README.md), [`exitcode`](../../exitcode/README.md), [`formview`](../../formview/README.md), [`refs`](../../refs/README.md), [`tui`](../../tui/README.md), `busypeople.tech/server/pkg/integration/forms`.
