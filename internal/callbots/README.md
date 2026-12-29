# callbots

The bots of the integrations in a call, which listen to the people who let them: what [`bp calls`](../commands/calls/README.md) and [`bp events call`](../commands/events/README.md) share. A call has one at most, and who started it, or organizes its event, invites and removes it.

## Usage

```go
callbots.Command(st, callbots.Host{
	Title: loc.Get("Chat"), Alone: loc.Get("<chat>"), WithBot: loc.Get("<chat> <bot>"), WithAnyBot: loc.Get("<chat> [bot]"),
	Complete: complete.Spec{Args: []complete.Func{refs.CompleteChats(st)}},
	Open:     openCall, // the call going on, as a *callbots.Call
})
```

| Function / type | Does                                                                                                         |
|-----------------|--------------------------------------------------------------------------------------------------------------|
| `Command`       | The `bots` subcommand: `list`, `invite` (with `--project`) and `remove`                                      |
| `Host`          | What has the call, a chat or an event: its argument, flags and completion, and how to find the call going on |
| `Call`          | That call: its name, its bots, and the calls of the API that invite and remove one                           |
| `Bot`, `Names`  | A bot of a call; bots in words, with what each is doing                                                      |

- **Inviting:** a bot is named by its name, its handle (`acme`, `@acme`) or its id, among those the server says can join calls.
- **Removing:** a bot is named by its name or its id; without one, the only bot there is removed.

## Dependencies

[`app`](../app/README.md), [`complete`](../complete/README.md), [`conversation`](../conversation/README.md), [`exitcode`](../exitcode/README.md), [`i18n`](../i18n/README.md), [`paging`](../paging/README.md), [`refs`](../refs/README.md), the server's `pkg/api`.
