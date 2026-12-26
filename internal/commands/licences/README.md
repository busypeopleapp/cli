# licences

`bp licences` (`bp licenses`): the third-party packages BusyPeople is made with, and their licenses, like the web app's Licenses page. It merges what bp ships ([`licences`](../../licences/README.md)) and what the server of the workspace ships (`GET /licences`).

## Usage

```go
commands := []app.CommandFunc{licences.Command}
```

```sh
bp licences
bp licences --cli --name charm
bp licences --server --json --jq '.[] | select(.licence == "MPL-2.0") | .source'
```

- **Output:** the name, the version, the license and what includes the package (`bp`, `server`); every package, without a limit. JSON has `name`, `version`, `licence`, `source`, `modification`, `text` and `origins` (`cli`, `server`). With `--cli` or `--server` alone, the other list isn't read: `origins` then only has the one asked for.
- **The server's list** is a public route, read without a token (`app.State.Anonymous`): an ended session doesn't prevent it. It is the server of the current workspace, or of `--workspace`. Without any sign-in, or with `--cli`, no request is made.
- **When it can't be read** (not signed in, unreachable, too old), bp's own packages are listed, the reason goes to stderr, and the exit code is 0. With `--server` alone, it is an error: 3 when not signed in, 7 when the server is too old.
- **Interactive mode**, without any of the three flags (nor `--quiet`): a full-screen view (`Browser`, on `tui.NewFilter`). It opens on bp's own packages, and the server's join them once read. Each key searches in the name and the license, in memory. `ctrl+x` shows or hides bp's packages, `ctrl+s` the server's, `ctrl+l` picks licenses, each with its number of packages. Enter opens a package in the pager, with the text of its license as it is; leaving it finds the search, the filters and the cursor again. With one of the flags, the list is printed, or opened in a table when it is taller than the terminal: Enter opens a package there too.

## Commands

| Command       | Alias      | Arguments, flags                     | Does                                            |
|---------------|------------|--------------------------------------|-------------------------------------------------|
| `bp licences` | `licenses` | `--cli`, `--server`, `--name <text>` | Lists the third-party packages, or browses them |

`--name` completes with the names of bp's own packages.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`exitcode`](../../exitcode/README.md), [`i18n`](../../i18n/README.md), [`licences`](../../licences/README.md), [`tui`](../../tui/README.md), the server's `pkg/api`.
