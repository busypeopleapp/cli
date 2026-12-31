# formview

The forms of bots in the terminal: their questions asked one after the other, for [`bp messages act`](../commands/messages/README.md) and [`bp chat`](../commands/chat/README.md), and printed without asking anything, for scripts. What to ask and what is wrong come from [`botforms`](../botforms/README.md).

## Usage

```go
filler := &formview.Filler{Forms: c, Env: env, Wait: botforms.DefaultWait}
s, err := filler.Fill(ctx, s) // Until the form is done or canceled.
```

| Function                | Does                                                                                                       |
|-------------------------|------------------------------------------------------------------------------------------------------------|
| `Filler.Fill`           | Asks, sends and waits, step after step; an error when the person leaves, which says what becomes of it     |
| `Ending`, `Failed`      | What to say of a form that is over, and of one its bot never gave                                          |
| `Agree`                 | Asks what a button wants asked: that a person presses it (`--yes` doesn't answer that), then its `confirm` |
| `Print`, `WaitAndPrint` | The form as it is, as the API gives it in the JSON modes                                                   |
| `Refuse`                | The rules broken by input, in the JSON modes, and the error that says them                                 |
| `WaitFlag`, `FlagWait`  | `--wait`                                                                                                   |

- **Buttons come last**, in a menu that also changes an answer, cancels the form, or leaves it. Esc and Ctrl+C leave: the form stays open, and what wasn't sent is lost, as bp writes it nowhere.
- **A form refused for now** (`BotUnavailable`), or by a server that doesn't say why while the form didn't move, goes back to the buttons with the answers kept. One that moved goes on from where it is.
- **A form that can no longer be sent**, over or its button used, replaced or removed meanwhile, shows the answers whole, to copy them; `Inside` a view, it waits for the person before giving the terminal back. The error exits 6 and never holds an answer.
- **A long text** is written in the user's editor, through a temporary file deleted when it quits.
- **Pickers** list what the person sees. The chat picker leaves out the end-to-end encrypted chats, and the label picker lists the labels of the input's project.

## Dependencies

[`app`](../app/README.md), [`botforms`](../botforms/README.md), [`conversation`](../conversation/README.md), [`exitcode`](../exitcode/README.md), [`i18n`](../i18n/README.md), [`output`](../output/README.md), [`paging`](../paging/README.md), [`private`](../private/README.md), [`refs`](../refs/README.md), [`richtext`](../richtext/README.md), [`tui`](../tui/README.md), `busypeople.tech/server/pkg/api` and `pkg/integration/forms`.
