# reminders

`bp reminders` (`bp rem`): the user's reminders in their workspace, and those they set for others. It covers dates of pages asking to be reminded, first dates of to-dos, reminders set from chats (`/remindme`, or `/remind @someone`) and reminders set alone with a note.

## Usage

```go
commands := []app.CommandFunc{reminders.Command}
```

```sh
bp reminders
bp rem ls --state overdue,upcoming
bp rem add "tomorrow 9:00" Call the bank
bp rem add friday "Review the plan" --for bob@example.com
bp rem done 0199e000-0000-7000-8000-000000000010
bp rem others
```

- **List** (`bp reminders` alone, or `ls`): by when they are due (`GET /documents/reminders`), with the list flags.
  - **`--state`:** `overdue` (due, neither done nor turned off, sent or not), `upcoming`, `done`, `sent` or `disabled`, repeated or comma-separated; all without it. The API takes one state a call: bp reads each, and merges them by when they are due, each reminder once, `--limit` in all.
  - **Interactive mode:** a view (`tui.Table` in a model of its own) of the overdue and upcoming reminders, or of the `--state` given.
    - `f` picks the states shown (`tui.PickMany`, through `tui.Exec`); the title names them.
    - `d` marks the selected reminder done, or not done; `o` turns it off, or back on. The list is read again, and the footer says what changed, or why the server refused.
    - Enter opens the reminder's page as Markdown in glow's reader (`output.Printer.OpenMarkdown`); ctrl+o as a preview, its pictures drawn, until Enter (`PrintMarkdown`).
  - **Columns:** `WHAT` is the note, else the page's name, else the chat's. `FROM` is `page`, `to-do`, `chat` or `note`. `STATE` is `done`, `off`, `overdue` or `upcoming`.
  - **Pages:** the server answers 206 for a part of the list without declaring it in its spec, so bp reads that body itself (`paging.Raw`).
- **Count**: as the list counts them, with `--state` (`GET /documents/reminders/count`): a count per state, added, or, when `sent` or `disabled` overlap with others, the reminders listed, each once.
- **Add** (`set`): `<when> [note...]` (`POST /documents/reminders`).
  - **When:** `in 2h`, `tomorrow 9:00`, `friday`, `17:30`, `2026-12-24 08:00` (`when.Moment`). A day without a time reminds at 9:00. A time past is refused.
  - **Time zone:** `when` is read in `--tz` (IANA), else in the local time zone, which bp sends along, so that `in 2h` stays right when the user's BusyPeople profile has another zone. Without either, the server uses the profile's.
  - **`--for`:** another member to remind (an email, a name, an id).
  - **`--chat`, `--message`:** a chat as `bp chats` names it, and a message by its number there or its id. Without `--chat`, a note is required.
  - **Form:** run without arguments in interactive mode, it asks for when, the note and the member.
- **Done** and **off**: mark a reminder done, or turn it off before it is sent; `--undo` reverts (`PATCH /documents/reminders/{id}`). A to-do's reminder is done with its to-do, and a reminder already sent can't be turned off: bp says so (409).
- **Others**: the reminders the user set for others, with who they are for (`GET /documents/reminders/others`). **Cancel** cancels one before it is sent (`DELETE /documents/reminders/{id}`).
- **Completion:** reminder ids complete with when they are due and what they are about (upcoming and overdue ones, or those set for others).

## Commands

| Command               | Alias     | Arguments, flags                                           | Does                                 |
|-----------------------|-----------|------------------------------------------------------------|--------------------------------------|
| `bp reminders list`   | `rem ls`  | `--state`, list flags                                      | Lists my reminders                   |
| `bp reminders count`  |           | `--state`                                                  | Counts them                          |
| `bp reminders add`    | `rem set` | `<when> [note...]`, `--for`, `--chat`, `--message`, `--tz` | Sets a reminder                      |
| `bp reminders done`   |           | `<id>`, `--undo`                                           | Marks it done                        |
| `bp reminders off`    |           | `<id>`, `--undo`                                           | Turns it off                         |
| `bp reminders others` |           | list flags                                                 | Lists the reminders I set for others |
| `bp reminders cancel` |           | `<id>`                                                     | Cancels one I set for someone        |

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`when`](../../when/README.md), the server's `pkg/api`, `google/uuid`.
