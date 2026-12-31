# botforms

The forms that the buttons of bots' messages open: their routes, and the answers of a person to one step. It asks and prints nothing: [`formview`](../formview/README.md) does. The rules, the conditions and the types are the server's own code, `busypeople.tech/server/pkg/integration/forms`; nothing here checks them again.

## Usage

```go
c := botforms.Client{St: st, WS: ws, R: r}
s, err := c.Open(ctx, chat, message, key)
s, err = c.Wait(ctx, s, botforms.DefaultWait)
step, err := botforms.NewStep(st.Locale, s) // Says to update bp when it doesn't know the form.
for parts, it := step.Next(); it != nil; parts, it = step.Next() {
	v, rule := step.Read(it, ask(parts, it))
	step.Answer(it.ID, v)
}
values, err := step.Check("send") // A *BrokenError when rules are broken.
s, err = c.Submit(ctx, s, "send", values)
```

| Function or type                 | Does                                                                                                                    |
|----------------------------------|-------------------------------------------------------------------------------------------------------------------------|
| `Client.Open`, `Read`, `Cancel`  | The routes of a form                                                                                                    |
| `Client.Submit`                  | Sends values once, as the next submission; without an answer of the server, the error says that they may have been sent |
| `Over`, `Moved`                  | The error of a form that can no longer be sent; whether a form read again isn't where it was                            |
| `Client.Wait`                    | Waits for the bot with the realtime socket, or reads every second; the form as it is once the time is up                |
| `BrokenError`                    | The rules broken, by input, never the values                                                                            |
| `Step`, `NewStep`                | A step being filled in: starts with the values last sent, else those of the form                                        |
| `Step.Next`, `Again`             | What to show then ask next, conditions followed after each answer; has an input asked again                             |
| `Step.Value`, `Answer`, `Broken` | An answer, kept even while its input is hidden; the first rule one breaks                                               |
| `Step.Read`, `Typed`, `Expects`  | An answer as typed to the value sent, and back; what to type                                                            |
| `Step.Check`, `CheckValues`      | The values to send with a button, once checked: the answers, or a JSON object                                           |
| `Step.Explain`, `Wrong`          | What a rule broken means: the form's own text, else bp's                                                                |
| `Step.Now`, `Clock`, `Zone`      | The moment in the time zone the server gives with the form, which `today` and `now` follow, whatever the computer's     |
| `Say`, `SayLines`                | A text of the bot in the person's language, else in English, safe for a terminal                                        |

It embeds Go's time zones (`time/tzdata`), which Windows lacks. The tests run the shared cases of the protocol, from the module of the server.

## Dependencies

[`app`](../app/README.md), [`conversation`](../conversation/README.md), [`exitcode`](../exitcode/README.md), [`i18n`](../i18n/README.md), [`live`](../live/README.md), [`refs`](../refs/README.md), [`session`](../session/README.md), [`when`](../when/README.md), `busypeople.tech/server/pkg/api`, `pkg/integration/forms` and `pkg/realtime`.
