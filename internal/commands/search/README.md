# search

`bp search` (`bp s`): tasks, pages and messages found by words, together, grouped by kind.

## Usage

```go
commands := []app.CommandFunc{search.Command}
```

```sh
bp s release plan
bp s cart --in tasks --open
bp s "#124"
bp s outage --in messages -L 50 --json
```

- **Words:** what holds words starting with each word given, case and accents ignored.
- **Kinds:** `--in` picks among `tasks`, `docs` and `messages` (comma-separated or repeated); all without it. `--limit` (30 by default) and `--all` apply to each kind.
  - **Tasks:** title and description, or a number (`#123`); open ones first, `--open` for them only (`GET /projects/tasks/search`).
  - **Pages:** name and text (`GET /documents/search`). Task and milestone descriptions and comments, which the same search finds, are left out: tasks are searched on their own.
  - **Messages:** the public channels, and the closed channels and topics the user is a member of; never private chats (`GET /chats/search`, most recent first, by offset, 100 at a time). Authors are named in batches (`refs.Resolver.MemberNames`); a message without readable text shows `(encrypted)`.
- **Output:** a Markdown card with a section per kind, rendered in interactive mode, as is in plain mode. Excerpts are on one line, the people, tasks and pages they mention named (`refs.Resolver.Excerpts`), the words found in bold, and the Markdown they may hold cut anywhere is escaped. JSON has `tasks`, `docs` and `messages`, only those searched.
- **Interactive mode:** a search as you type (`tui.Finder`), the words given as its first query. It searches once typing pauses, with `--in`, `--open` and `--limit`, and groups the results by kind. The arrows move among them, Enter opens one as Markdown in glow's reader (`output.Printer.OpenMarkdown`), and ctrl+o as a preview, its pictures drawn, until Enter (`PrintMarkdown`): a task's name and description, a page, or a message. Esc quits.
- **Without words:** interactive mode opens the empty search; plain and JSON modes refuse it.

## Commands

| Command     | Alias | Arguments, flags                           | Does                               |
|-------------|-------|--------------------------------------------|------------------------------------|
| `bp search` | `s`   | `<words...>`, `--in`, `--open`, list flags | Searches tasks, pages and messages |

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`i18n`](../../i18n/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`tui`](../../tui/README.md), the server's `pkg/api`, `google/uuid`.
