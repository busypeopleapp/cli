# auth

`bp auth`: signs in to workspaces and to an instance's administration, through the browser, and manages those sessions (see [`session`](../../session/README.md) for the flow and where sessions are kept).

## Usage

```go
commands := []app.CommandFunc{auth.Command}
```

- **Sign-in** opens the web app's sign-in page in the browser, then waits for it.
  - The link is printed on stderr in every mode, in case the browser didn't open.
  - With `--no-browser`, the user opens the link on any device and types the code the page shows: in a form in interactive mode, or as a line of stdin otherwise.
- **The workspace a command is about:** its argument (address, alias, host, id or slug), else `--workspace` (`BP_WORKSPACE`), else the current workspace (`app.State.FindWorkspace`).
- **Refresh:** `status`, like every command outside `bp auth`, refreshes a session older than a day first (`app.State.Session`); `refresh` does it now; the others leave sessions as they are.
- **Exit codes:**
  - 3: not signed in, or the session ended.
  - 4: no such workspace.
  - 7: the server's version doesn't match bp's.
  - 2: an admin host given to `workspace`, or a workspace given to `use` that is an admin session.
- **JSON:**
  - `workspace`, `instance`, `use`, `refresh` and `logout` give the workspace (`session.Workspace`).
  - `list` gives the workspaces, each with `current` (`Item`).
  - `status` gives the workspace with `session`, `method` and `server_version` (`Status`).
  - `token` gives `{host, token}` (`Token`).

## Commands

| Command             | Alias | Arguments, flags                     | Does                                                          |
|---------------------|-------|--------------------------------------|---------------------------------------------------------------|
| `bp auth`           | `a`   |                                      | Sign in to workspaces and manage their sessions               |
| `bp auth workspace` | `ws`  | `<address>` `--no-browser` `--alias` | Signs in to a workspace, makes it current                     |
| `bp auth instance`  | `in`  | `<address>` `--no-browser`           | Signs in to the instance's administration (any address of it) |
| `bp auth list`      | `ls`  |                                      | Workspaces signed in to, the current one marked, expiry       |
| `bp auth use`       | `u`   | `<workspace>`                        | Changes the current workspace                                 |
| `bp auth status`    | `st`  | `[workspace]`                        | User, workspace, sign-in method, expiry, server version       |
| `bp auth refresh`   |       | `[workspace]`                        | Refreshes the session now                                     |
| `bp auth logout`    | `out` | `[workspace]` `--all`                | Ends the session on the server and forgets it                 |
| `bp auth token`     |       | `[workspace]`                        | Prints the session's token alone, for scripts                 |

The workspace arguments and `--workspace` complete the workspaces signed in to (`app.CompleteWorkspaces`).

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), the server's `pkg/api`.

## Configuration

| Source                        | Does                                                                                                                |
|-------------------------------|---------------------------------------------------------------------------------------------------------------------|
| `--workspace`, `BP_WORKSPACE` | The workspace, when no argument names one                                                                           |
| `BP_TOKEN`                    | `status` uses it instead of the stored session (see `app.State.Session`); the other commands manage stored sessions |
| `BROWSER`                     | The browser that opens the sign-in page                                                                             |
| `--timeout`                   | Each request's timeout; the wait for the browser has none (Ctrl+C stops it)                                         |
