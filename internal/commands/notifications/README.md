# notifications

`bp notifications` (`bp n`, `bp inbox`): the user's inbox in their workspace. It covers what happened that concerns them, what comes as it happens, their unread count, marking notifications read, and how unread ones are emailed.

## Usage

```go
commands := []app.CommandFunc{notifications.Command}
```

```sh
bp n ls -u
bp n watch --jsonl --jq .text
bp n count
bp n read 0199c000-0000-7000-8000-000000000001
bp n read --all
bp n email set --digest daily --at 08:30
```

- **List** (`ls`): newest first, with the list flags (`--limit`, `--all`...), and `--unread` (`-u`) for the unread ones only (`GET /notifications`).
  - **Columns:** `NEW` marks unread ones; `WHAT` is a sentence with who did it.
  - **Names:** they are read in batches of 50, the server's most (`GET /workspaces/members_batch`). A guest is named from the notification's data, by name or email; an actor who left is "Former member".
  - **Sentences:** they follow the web app's wording, one per kind. They name no subject, because that would take one call per notification; an unknown kind shows the kind itself.
  - **JSON:** the API's notifications, each with its `text`.
  - **Interactive mode:** a `tui.Table`.
    - Enter opens what the notification is about as Markdown in glow's reader (`output.Printer.OpenMarkdown`), ctrl+o as a preview, its pictures drawn, until Enter (`PrintMarkdown`): the task (its name and description) or the page. Otherwise, as for the reminder of a date in a comment, it shows the sentence, the date and, for a reminder, the excerpt of its description. Both also mark the notification read.
    - `c` copies the bp command that shows the subject to the clipboard (OSC 52). The footer says what was copied (green), that there is nothing to copy (blue), or the error (red). Some of these commands come with later milestones, all before publication.
      - Tasks: `bp t c ls <n>` for a comment, `bp p show <project>` for several assigned at once, `bp t show <n>` otherwise.
      - Pages: `bp d comments ls`, `bp d approvals ls` or `bp d show <page>`.
      - Events: `bp ev show <event>` (with `--occurrence`), or `bp ev call show` for a guest waiting or a bot that didn't join its call.
      - Calls of chats: `bp calls current <chat>`, for a bot that didn't join.
      - Exports: `bp me export download <export>` or `bp me export ls`.
      - Reminders: `bp rem show <id>`, or `bp rem ls` for older notifications, which don't name theirs. Emoji: `bp wsp emoji ls`.
      - Integrations: `bp int approve`, `bp int webhook resume` or `bp int show`.
    - `q` goes back to the list, then quits.
- **Watch** (`w`): prints the notifications that come after it started, the oldest first, until Ctrl+C. A `notification` frame only carries a kind, so [`live`](../../live/README.md) has the list read again: nothing is missed over a lost connection, and a server without realtime is read every 5 s. It marks nothing read, and refuses `--json`, whose document would never end (`--jsonl`).
- **Count**: the unread count (`GET /notifications/unread_count`); JSON is `{"unread": n}`.
- **Read**: marks the notifications given read by their id, in calls of 200, or all of them with `--all` (`POST /notifications/read`). It prints how many were marked.
- **Email**: the digest of unread notifications (`GET` and `PUT /notifications/email`).
  - **Modes:** `daily` sends one email a day at `--at` (HH:MM, the user's time zone). `batched` sends up to `--per-day` emails a day (1 to 24), none while the user is online. `off` sends none.
  - **set** merges the flags given with the current preferences.
  - **No mailer:** an instance that sends no emails answers 501, and bp says so.
  - **No `--kind`:** the API has no per-kind setting.

## Commands

| Command                      | Alias          | Arguments, flags                | Does                                     |
|------------------------------|----------------|---------------------------------|------------------------------------------|
| `bp notifications list`      | `n ls`         | `--unread/-u`, list flags       | Lists my notifications, newest first     |
| `bp notifications watch`     | `n w`          |                                 | Prints my new notifications as they come |
| `bp notifications count`     | `n count`      |                                 | Counts my unread notifications           |
| `bp notifications read`      | `n read`       | `[id...]`, `--all`              | Marks notifications read                 |
| `bp notifications email get` | `n email show` |                                 | Shows the email digest                   |
| `bp notifications email set` | `n email set`  | `--digest`, `--at`, `--per-day` | Changes the email digest                 |

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`live`](../../live/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), the server's `pkg/api`, `google/uuid`.
