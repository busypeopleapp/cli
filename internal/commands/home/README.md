# home

`bp home` (`bp h`): the user's home in their workspace, as the web app's home page shows it: what needs them, their week in figures, who they work with, and the pages they read first.

## Usage

```go
commands := []app.CommandFunc{home.Command}
```

```sh
bp home
bp h summary
bp h pulse
bp h team
bp h rf
```

- **Dashboard** (`bp home` without subcommand): what needs the user (the counts of `summary` that are not zero), their first 10 open tasks (as `bp t mine` lists them, overdue first) and the events of their default calendar over the next 7 days (cancelled ones left out; busy when the details are hidden; none when the workspace has no calendars). A Markdown card, rendered in interactive mode, as is in plain mode; JSON has `summary`, `tasks` and `events`.
- **Summary**: overdue tasks, tasks due today, invitations to answer, pages to review, unread mentions, overdue reminders and unread notifications (`GET /home/summary`).
- **Pulse**: open tasks and tasks done this week in the user's projects, pages in review, their events this week, and their 10 most recently active projects with their current sprint (`GET /home/pulse`). The server fixes the period (the week, from Monday): no `--period`.
- **Team**: the user's groups and projects with their member counts, then up to 20 people they share the most of them with (`GET /home/team`); JSON has the members of each group and project too.
- **Read first** (`rf`): the pages to read first, the workspace's, then the groups', then the projects' (`GET /home/start-here`, 100 at most); `FROM` says whose lists a page is in. In interactive mode it is a menu (`tui.Table`): arrows move, `/` filters, Enter opens the page (its latest version) as Markdown in glow's reader (`output.Printer.OpenMarkdown`), ctrl+o as a preview, its pictures drawn, until Enter (`PrintMarkdown`), `q` goes back to the menu, then quits. Plain and JSON modes print the list.

## Commands

| Command              | Alias | Arguments, flags | Does                                        |
|----------------------|-------|------------------|---------------------------------------------|
| `bp home`            | `h`   |                  | The dashboard                               |
| `bp home summary`    |       |                  | Counts what needs me                        |
| `bp home pulse`      |       |                  | My week in figures and most active projects |
| `bp home team`       |       |                  | Who I work with                             |
| `bp home read-first` | `rf`  |                  | The pages I read first                      |

## Dependencies

[`agenda`](../../agenda/README.md), [`app`](../../app/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), the server's `pkg/api`.
