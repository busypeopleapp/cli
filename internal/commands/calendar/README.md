# calendar

`bp calendar` (`bp cal`): my agenda, my calendars and those I subscribed to, their iCal feeds, the passwords of calendar apps, the time my events take and when two people are free.

## Usage

```go
commands := []app.CommandFunc{calendar.Command}
```

```sh
bp cal                                  # this week, full screen
bp cal --month --date 2027-01-15
bp cal ls --shared                      # what I can subscribe to
bp cal subscribe Holidays
bp cal display Holidays --color '#0a6cb0'
bp cal create "Meeting room" --shared --no-overlap
bp cal free bob@example.com --duration 45m --after tomorrow
bp cal stats --month
bp cal app-passwords add Phone
```

| Command                                      | Alias         | Arguments and flags                                                                                    | Does                                                                                                       |
|----------------------------------------------|---------------|--------------------------------------------------------------------------------------------------------|------------------------------------------------------------------------------------------------------------|
| `bp calendar`                                | `bp cal`      | `--day`, `--week`, `--month`, `--date`                                                                 | The events of the calendars I show: the [`agenda`](../../agenda/README.md) view, a list in the other modes |
| `bp cal list`                                | `bp cal ls`   | `--shared`, `--member`                                                                                 | My list, the shared calendars, or those of a member                                                        |
| `bp cal show`                                |               | `[calendar]`                                                                                           | A calendar, my default one without a name                                                                  |
| `bp cal create`                              | `bp cal new`  | `<name>`, `--shared`, `--description`, `--color`, `--visibility`, `--members-can-edit`, `--no-overlap` | Creates a calendar                                                                                         |
| `bp cal update`                              | `bp cal edit` | `<calendar>`, `--name` and the same but `--shared`                                                     | Changes it for everyone                                                                                    |
| `bp cal delete`                              | `bp cal rm`   | `<calendar>`                                                                                           | Deletes it with its events, once confirmed                                                                 |
| `bp cal display`, `hide`                     |               | `<calendar>`, `--color` (`display`)                                                                    | Shows it in my views, or not, in a color of mine                                                           |
| `bp cal subscribe`, `unsubscribe`            |               | `<calendar>`                                                                                           | Adds it to my list, or takes it out                                                                        |
| `bp cal feed show`, `create`, `revoke`       |               | `<calendar>`                                                                                           | Its iCal feed; `create` prints the secret URL, given only then                                             |
| `bp cal stats`                               |               | `--week`, `--month`, `--year`, `--date`                                                                | The events counted, and their hours by day or month                                                        |
| `bp cal free`                                |               | `<member>`, `--duration`, `--after`                                                                    | The next time we are both free; exits 4 without one                                                        |
| `bp cal app-passwords list`, `add`, `revoke` | `ls`, `rm`    | `<name>`                                                                                               | The passwords calendar apps read my calendars with (CalDAV)                                                |

- **A calendar** is named by its name (case ignored) among my list then the shared ones, by its id, or `default` for my default one, which may have no name.
- **`hide`** keeps my color: the server's route sets both, so the current one is sent again.
- **`stats`** counts my own calendars and the invitations I accepted or answered maybe, together: the server has no count by calendar.

## Dependencies

[`agenda`](../../agenda/README.md), [`app`](../../app/README.md), [`complete`](../../complete/README.md), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), [`when`](../../when/README.md).
