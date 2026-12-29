# integrations

`bp integrations` (`bp int`): the integrations of the workspace, for its admins: adding them from their manifest, approving what they ask for, finishing their setup, and following their webhooks and calls.

## Usage

```go
commands := []app.CommandFunc{integrations.Command}
```

```sh
bp int preview https://acme.example.com/manifest.json
bp int add https://acme.example.com/manifest.json
bp int ls
bp int deliveries acme --failed
bp int webhook resume acme
bp int settings acme
```

## Commands

| Command                          | Alias | Arguments, flags                                | Does                                                                     |
|----------------------------------|-------|-------------------------------------------------|--------------------------------------------------------------------------|
| `bp integrations list`           | `ls`  |                                                 | Id, name, handle, state, date added, summary                             |
| `bp integrations show`           |       | `<integration>`                                 | Its details, its state, what it may do, its logo in the interactive mode |
| `bp integrations preview`        |       | `<manifest URL>`                                | What it is and asks for, adding nothing                                  |
| `bp integrations add`            |       | `<manifest URL>` `--digest` `--no-browser`      | Adds it once agreed (or `--yes`), and opens its setup                    |
| `bp integrations setup`          |       | `<integration>` `--no-browser`                  | Opens its setup, to finish it or run it again                            |
| `bp integrations settings`       |       | `<integration>` `--no-browser`                  | Opens its own settings, on its site                                      |
| `bp integrations approve`        |       | `<integration>`                                 | Approves its update, after a confirmation or `--yes`                     |
| `bp integrations remove`         | `rm`  | `<integration>...`                              | Removes them, after a confirmation or `--yes`                            |
| `bp integrations secret rotate`  |       | `<integration>` `--no-browser`                  | Drops its secret, after a confirmation or `--yes`, and opens its setup   |
| `bp integrations webhook resume` |       | `<integration>`                                 | Resumes its webhook, paused after failing for a day                      |
| `bp integrations deliveries`     |       | `<integration>` `--failed` `--limit/-L` `--all` | What its webhook was sent, 7 days                                        |
| `bp integrations calls`          |       | `<integration>` `--failed` `--limit/-L` `--all` | Its API calls                                                            |
| `bp integrations scopes`         |       |                                                 | The scopes a manifest can ask for                                        |

- **What is approved is what was shown:** `add` and `approve` send back the digest of the manifest bp showed, and the server refuses another one. `--digest`, from an earlier `preview`, refuses a manifest that changed since.
- **Setup** happens on the site of the integration: bp opens the link in the browser, web pages only, or prints it with `--no-browser` or when no browser opens. Its code works once, for 5 minutes. Its own **settings** open the same way, when its manifest has any and its setup is finished: nothing changes in the workspace.
- **View:** in the interactive mode, `ls` is a view: Enter or `o` shows an integration, `n` adds one, `s` opens its setup, `w` its own settings, `a` approves its update, `l` lists its deliveries, `c` its calls (the last 200), `r` resumes its webhook, `d` removes it. The keys that don't apply are off.
- **`--failed`** is filtered by bp, which reads pages until there are enough: the API has no filter for it.
- **Refusals** show the details of the server: the problems of a manifest, which switch is off.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md) for the dates, [`exitcode`](../../exitcode/README.md), [`i18n`](../../i18n/README.md), [`images`](../../images/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`tui`](../../tui/README.md), the server's `pkg/api`.
