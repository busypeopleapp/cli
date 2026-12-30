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
bp rem add friday "Review the plan" --description - < notes.txt
bp rem show 0199e000-0000-7000-8000-000000000010
bp rem edit 0199e000-0000-7000-8000-000000000010 --when "monday 9:00"
bp rem done 0199e000-0000-7000-8000-000000000010
bp rem others
```

- **List** (`bp reminders` alone, or `ls`): by when they are due (`GET /documents/reminders`), with the list flags.
  - **`--state`:** `overdue` (due, neither done nor turned off, sent or not), `upcoming`, `done`, `sent` or `disabled`, repeated or comma-separated; all without it. The API takes one state a call: bp reads each, and merges them by when they are due, each reminder once, `--limit` in all.
  - **Interactive mode:** a view (`tui.Table` in a model of its own) of the overdue and upcoming reminders, or of the `--state` given.
    - `f` picks the states shown (`tui.PickMany`, through `tui.Exec`); the title names them.
    - `d` marks the selected reminder done, or not done; `x` turns it off, or back on. The list is read again, and the footer says what changed, or why the server refused.
    - Enter shows the reminder's details, as `show` does, in a `tui.Pager` over the list. From there, `o` (or Enter) opens in bp what it is linked to: its page or description as Markdown in glow's reader (`output.Printer.OpenMarkdown`), the comments of the page or task its comment is on (`bp d comments ls`, `bp t comments ls`), or its chat as `bp chat` does. `w` opens it on the web, at its block, thread or message, `e` edits it in the form of `edit`, `d` and `x` act as in the list, and `q` goes back. A key that can't work on the reminder isn't offered.
    - A reminder no longer there when it is changed (404) closes its details, and the list is read again.
    - ctrl+o shows its page as a preview, its pictures drawn, until Enter (`PrintMarkdown`).
  - **Columns:** `WHAT` is the note, else the page's name, else the chat's. `FROM` is `page`, `comment`, `task`, `milestone`, `to-do`, `chat` or `note`. `STATE` is `done`, `off`, `overdue` or `upcoming`.
  - **Comments and descriptions** have no name: `WHAT` says what they are ("A comment in Release plan", "A comment on #42 Ship it", "A task description"). Only the reminders without a page's name are looked up, together (`refs.Resolver.Locate`), never one by one. An older server doesn't say where a comment is: it shows as "A comment", and only `w` opens it.
  - **Pages:** the server answers 206 for a part of the list without declaring it in its spec, so bp reads that body itself (`paging.Raw`).
- **Count**: as the list counts them, with `--state` (`GET /documents/reminders/count`): a count per state, added, or, when `sent` or `disabled` overlap with others, the reminders listed, each once.
- **Add** (`set`): `<when> [note...]` (`POST /documents/reminders`).
  - **When:** `in 2h`, `tomorrow 9:00`, `friday`, `17:30`, `2026-12-24 08:00` (`when.Moment`). A day without a time reminds at 9:00. A time past is refused.
  - **Time zone:** `when` is read in `--tz` (IANA), else in the local time zone, which bp sends along, so that `in 2h` stays right when the user's BusyPeople profile has another zone. Without either, the server uses the profile's.
  - **Texts:** the note is a title, on one line of 140 characters at most; a longer one is refused before the call. `--description` (4,000 characters, several lines, `-` for stdin) says more, and needs a note. bp always sends it, even empty: without it, the server takes bp for an older client and splits a long note.
  - **`--for`:** another member to remind (an email, a name, an id).
  - **`--chat`, `--message`:** a chat as `bp chats` names it, and a message by its number there or its id. Without `--chat`, a note is required.
  - **Form:** run without arguments in interactive mode, it asks for when, the note, the description and the member.
- **Show** (`view`): one of my reminders, or one I set for someone (`GET /documents/reminders/{id}`): its title, its whole description, its date in its own time zone, its state, who set it and whom it is for. In interactive mode, the title heads the rest, and the description comes last, both set apart by a blank line.
  - **Dates** are in words in the locale in interactive mode (`i18n.Date`: Thursday, December 31, 2026), in the messages of the other commands too; the lists have them short (`i18n.Day`). The forms take and show ISO dates, which `when` reads.
  - **What it is linked to**, with the address that opens it: the page, at its block; the comment, at its thread in its page or task; the description, in its task or milestone; the chat, by its name or the other person's; the message, its author and a short extract. A private chat's message is opened on this machine. A message deleted, or that can't be read here, leaves the chat alone.
  - **JSON:** the API's reminder, with a `link`: `kind` (`page`, `comment`, `task_description`, `milestone_description`, `chat` or `message`), `name`, `url`, and `author` and `extract` for a message.
  - **`--web`** opens that address instead.
- **Edit** (`update`): `--note`, `--description`, `--when`, `--tz` of a reminder I set for myself, until it is sent (`PATCH /documents/reminders/{id}`). Only what is given is sent; an empty `--description` removes it.
  - **When:** read as `add` does, in `--tz`, else in the reminder's own time zone.
  - **Form:** without a flag in interactive mode, a form starts with what the reminder is now; otherwise, that is a usage error.
- **Older servers:** those without descriptions have no route to read one reminder either, and answer it 405. `show`, `edit` and `add --description` then say the server is too old (exit 7), rather than losing the description.
- **Done** and **off**: mark a reminder done, or turn it off before it is sent; `--undo` reverts (`PATCH /documents/reminders/{id}`). A to-do's reminder is done with its to-do, and a reminder already sent can't be turned off: bp says so (409).
- **Others**: the reminders the user set for others, with who they are for (`GET /documents/reminders/others`). **Cancel** cancels one before it is sent (`DELETE /documents/reminders/{id}`).
- **Completion:** reminder ids complete with when they are due and what they are about (upcoming and overdue ones, or those set for others; `show` takes both, `edit` those it can change).

## Commands

| Command               | Alias        | Arguments, flags                                                            | Does                                 |
|-----------------------|--------------|-----------------------------------------------------------------------------|--------------------------------------|
| `bp reminders list`   | `rem ls`     | `--state`, list flags                                                       | Lists my reminders                   |
| `bp reminders count`  |              | `--state`                                                                   | Counts them                          |
| `bp reminders show`   | `rem view`   | `<id>`, `--web`                                                             | Shows one, and what it is linked to  |
| `bp reminders add`    | `rem set`    | `<when> [note...]`, `--description`, `--for`, `--chat`, `--message`, `--tz` | Sets a reminder                      |
| `bp reminders edit`   | `rem update` | `<id>`, `--note`, `--description`, `--when`, `--tz`                         | Changes one I set for myself         |
| `bp reminders done`   |              | `<id>`, `--undo`                                                            | Marks it done                        |
| `bp reminders off`    |              | `<id>`, `--undo`                                                            | Turns it off                         |
| `bp reminders others` |              | list flags                                                                  | Lists the reminders I set for others |
| `bp reminders cancel` |              | `<id>`                                                                      | Cancels one I set for someone        |

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`private`](../../private/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), [`when`](../../when/README.md), the server's `pkg/api`, `google/uuid`.
