# poll

`bp poll`: the polls of the chats, created, voted on, shown with who chose what, and closed. A poll is a message of its chat: [`bp messages`](../messages/README.md) lists, deletes and pins it as any other, and [`bp chat`](../chat/README.md) votes with `v`.

## Usage

```go
commands := []app.CommandFunc{poll.Command}
```

```sh
bp poll create general Lunch? -o Pizza -o Soup --closes "today 11:30"
bp poll show general 42
bp poll vote general 42 pizza          # or its number: 1
bp poll vote general 43 Monday Friday  # a poll that takes several choices
bp poll retract general 42
bp poll add-option general 42 Thai food
bp poll close general 42
```

| Command              | Alias         | Arguments and flags                                                                                                | Does                                              |
|----------------------|---------------|--------------------------------------------------------------------------------------------------------------------|---------------------------------------------------|
| `bp poll create`     | `bp poll new` | `<chat> <question...>`, `--option/-o`, `--multiple/-m`, `--anonymous`, `--open-options`, `--closes`, `--thread/-t` | Posts a poll                                      |
| `bp poll show`       | `bp poll s`   | `<chat> <poll>`                                                                                                    | Its options, votes and voters                     |
| `bp poll vote`       | `bp poll v`   | `<chat> <poll> [option...]`                                                                                        | Votes, in place of my votes there                 |
| `bp poll retract`    |               | `<chat> <poll>`                                                                                                    | Takes my votes back                               |
| `bp poll add-option` | `bp poll add` | `<chat> <poll> <text...>`                                                                                          | Adds an option, when the author lets people do so |
| `bp poll close`      |               | `<chat> <poll>`                                                                                                    | Ends the votes, once confirmed                    |

- **A poll** is named by the number of its message, or by its id. It is read again before each action, through its thread (`refs.Resolver.Message`), so that its options and votes are those of now. The id of a poll in a thread can't be read: use its number.
- **An option** is named by its text, case ignored, else by its number from 1.
- **`create`** without arguments asks for everything in the interactive mode. `--closes` takes what [`when`](../../when/README.md) reads; a day alone closes the poll at its end.
- **`vote`** without an option asks in the interactive mode.
- **Private chats** are end-to-end encrypted, and have no polls.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md), [`refs`](../../refs/README.md), [`tui`](../../tui/README.md), [`when`](../../when/README.md).
