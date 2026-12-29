# events

`bp events` (`bp ev`): the events of the calendars, created, changed and deleted, one or a whole series; my invitations and my answers; the calls of events; and, for scripts, the realtime events of the whole workspace.

## Usage

```go
commands := []app.CommandFunc{events.Command}
```

```sh
bp ev ls Holidays --to 2027-02-01
bp ev create "Launch review" --start "friday 14:00" --duration 45m --attendee bob@example.com --call
bp ev create Standup --start "monday 9:30" --duration 15m --repeat weekdays
bp ev create "Day off" --start 2026-12-24 --duration 2d
bp ev update <event> --occurrence friday --start 10:00   # that one only, same day and length
bp ev rm <event> --occurrence friday --scope following
bp ev invitations                                        # y, m and n answer them
bp ev answer <event> maybe --comment "I may be late"
bp ev stream --kind project.event --jsonl --jq .data      # what changes in the projects
```

| Command                                    | Alias         | Arguments and flags                                                                                                                                                                                | Does                                                                           |
|--------------------------------------------|---------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|--------------------------------------------------------------------------------|
| `bp events list`                           | `bp ev ls`    | `[calendar]`, `--from`, `--to`                                                                                                                                                                     | The events of a calendar, or of those I show; 30 days by default               |
| `bp ev show`                               |               | `<event>`, `--occurrence`, `--web`                                                                                                                                                                 | An event, who is invited and their answers                                     |
| `bp ev create`                             | `add`, `new`  | `<title>`, `--calendar`, `--start`, `--end` or `--duration`, `--all-day`, `--repeat`, `--attendee`, `--location`, `--call`, `--busy`, `--private`, `--status`, `--body`, `--body-file`, `--editor` | Creates an event, in my default calendar by default                            |
| `bp ev update`                             | `bp ev edit`  | `<event>`, `--title`, `--remove-attendee` and the same but `--calendar`; `--occurrence`, `--scope`                                                                                                 | Changes what the flags say                                                     |
| `bp ev delete`                             | `bp ev rm`    | `<event>`, `--occurrence`, `--scope`                                                                                                                                                               | Deletes it, once confirmed                                                     |
| `bp ev answer`                             |               | `<event> <yes\|no\|maybe>`, `--occurrence`, `--comment`, `--remove`                                                                                                                                | Answers an invitation                                                          |
| `bp ev invitations`                        | `bp ev inv`   | `--from`, `--to`, `--answer`                                                                                                                                                                       | Those not answered, each event once; answered with a key interactively         |
| `bp ev call show`, `call end`              |               | `<event>`, `--occurrence`                                                                                                                                                                          | Where its call stands and who is in it; ends it, once confirmed                |
| `bp ev call bots list`, `invite`, `remove` | `ls`, `rm`    | `<event>`, a bot, `--occurrence`, `--project`                                                                                                                                                      | The bots listening to its call, through [`callbots`](../../callbots/README.md) |
| `bp events stream`                         | `bp ev watch` | `--kind` (repeatable)                                                                                                                                                                              | Prints the realtime events of the workspace as they come                       |

- **An event** is named by its id; completion shows titles. The occurrences of a series share its id, and `--occurrence` names one by its day (with its time when there are several), or by its original start in RFC 3339, which one moved keeps. An occurrence changed on its own has its own id.
- **A series is never changed or deleted whole by default:** without `--occurrence` or `--scope`, bp asks in the interactive mode, and refuses elsewhere.
- **Times** are read as [`when`](../../when/README.md) does. A `--start` day without a time makes an event of whole days, `--end` then being its last day. When updating, a time alone keeps the day, a day alone keeps the time, and the event keeps how long it lasts.
- **`--repeat`** takes `daily`, `weekdays`, `weekly`, `monthly`, `yearly`, `none`, or an RFC 5545 rule. `weekly` and `monthly` repeat on the day it starts.
- **`--attendee`** takes members, then any email address. On `update` it adds people and `--remove-attendee` takes some out: the server's route replaces the whole list, so bp sends it back changed.
- **Updates** send only the fields the flags give.
- **`bp ev stream`** prints the frames of the realtime socket ([`live.Stream`](../../live/README.md)) as they come, until Ctrl+C.
  - **What:** those of the current workspace and the user's own; the session also gets those of their other workspaces, left out.
  - **`--kind`** takes a frame type (`project.event`) or its first words (`document`, for every `document.*`). A kind the server doesn't have is refused, so that a typo doesn't wait forever.
  - **Output:** the frame as received with `--jsonl`; its kind, time and content otherwise. `--json` is refused: its document would never end.
  - **Missing events:** the server sends a frame once. A connection lost, then opened again, is told on stderr. A server without realtime is an error, and a session that ends exits with 3.
- **Starting a call** is left to the apps: a call needs somebody in it.

## Dependencies

[`agenda`](../../agenda/README.md), [`app`](../../app/README.md), [`complete`](../../complete/README.md), [`exitcode`](../../exitcode/README.md), [`live`](../../live/README.md), [`output`](../../output/README.md), [`refs`](../../refs/README.md), [`richtext`](../../richtext/README.md), [`tui`](../../tui/README.md), [`when`](../../when/README.md), the server's `pkg/api`, [Bubble Tea](https://github.com/charmbracelet/bubbletea).
