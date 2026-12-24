# doctor

`bp doctor`: checks the setup of bp and says how to fix what is wrong. It runs even when `config.toml` is wrong (`app.Lenient`), since that is one of the things it reports.

## Usage

```go
commands := []app.CommandFunc{doctor.Command}
```

The report goes through `Printer.Checks` ([`output`](../../output/README.md)): sections with a mark, a label, a detail and a hint per check in interactive mode, one `id status detail hint` row per check in plain mode, and an array of `{id, status, detail, hint}` in JSON. A check with the `error` status makes bp exit with 1; warnings don't change the exit code.

| Section       | Check id            | Checks                                                                                                                                                                                               |
|---------------|---------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| bp            | `bp.version`        | Version, Go, OS and architecture                                                                                                                                                                     |
| Configuration | `config.folder`     | Exists, is a folder, can't be read by other users (it holds sessions)                                                                                                                                |
| Configuration | `config.file`       | `config.toml` reads, its `theme`, `images` and `output` are valid, `BP_IMAGES` too                                                                                                                   |
| Configuration | `cache.folder`      | Can be written to                                                                                                                                                                                    |
| Servers       | `server.<api host>` | Each API of the workspaces signed in to answers `/monitoring/version`, and its version matches bp's `pkg/api`; not reached is an error with a network hint                                           |
| Servers       | `clock.<api host>`  | This computer's clock against the server's `Date`: a warning past a minute, since sessions end by the server's clock                                                                                 |
| Sessions      | `session.<host>`    | Each workspace or admin host signed in to: its token is there, it hasn't ended, and `GET /sessions` accepts it (nothing is refreshed); skipped when its server is not usable                         |
| Sessions      | `sessions`          | Skipped when nothing is signed in, with how to sign in                                                                                                                                               |
| Completion    | `completion.shell`  | Completion is loaded by the shell of `$SHELL`: bash, zsh (rc line, a folder of its `fpath` or oh-my-zsh plugin), fish; others are skipped                                                            |
| Terminal      | `terminal.output`   | The output mode and why                                                                                                                                                                              |
| Terminal      | `terminal.colors`   | Color profile, dark or light background                                                                                                                                                              |
| Terminal      | `terminal.size`     | Columns and rows                                                                                                                                                                                     |
| Terminal      | `terminal.images`   | The image protocol ([`images`](../../images/README.md)) and cell size; half-blocks give a warning with a hint for VS Code or tmux                                                                    |
| Tools         | `tools.editor`      | `editor` of `config.toml`, then `VISUAL`, then `EDITOR` ([`editor`](../../editor/README.md)), is found in `PATH`; the `vi` (`notepad`) fallback is a warning                                         |
| Tools         | `tools.pager`       | `pager` of `config.toml`, then `PAGER`, is found in `PATH`, else the built-in pager                                                                                                                  |
| Tools         | `tools.skill`       | The copies of the bp skill bp wrote, global and in the current directory ([`agentskill`](../../agentskill/README.md)): another version of bp is a warning (`bp skill update --all`), none is skipped |

zsh is asked for its `fpath` (`zsh -fc`, without the startup files of the user), since the folders it reads differ between systems.

With zsh and oh-my-zsh (`$ZSH`, or `~/.oh-my-zsh`), the completion check proposes a custom plugin: `_bp` in `$ZSH_CUSTOM/plugins/bp` and `bp` in `plugins=(...)` of `.zshrc`.

The `server.`, `clock.` and `session.` ids name the host they are about, since there is one of each per API and per workspace.

## Commands

| Command     | Alias | Arguments, flags | Does                                                           |
|-------------|-------|------------------|----------------------------------------------------------------|
| `bp doctor` |       |                  | Checks config, sessions, servers, completion, terminal, editor |

## Dependencies

[`app`](../../app/README.md), [`session`](../../session/README.md), the server's `pkg/api`, [`config`](../../config/README.md), [`exitcode`](../../exitcode/README.md), [`i18n`](../../i18n/README.md), [`images`](../../images/README.md), [`output`](../../output/README.md), [`version`](../../version/README.md).

## Configuration

| Source                                         | Does                                       |
|------------------------------------------------|--------------------------------------------|
| `SHELL`, `HOME`, `ZDOTDIR`                     | The shell and the rc files to look at      |
| `FPATH`, `PATH`                                | Given to zsh when asking for its `fpath`   |
| `ZSH`, `ZSH_CUSTOM`                            | oh-my-zsh and its custom folder            |
| `editor`, `pager`, `VISUAL`, `EDITOR`, `PAGER` | The tools checked                          |
| `images`, `BP_IMAGES`, `--no-images`           | A forced image protocol, or no image check |
| `TERM_PROGRAM`, `TMUX`                         | The hint given for blurry images           |
| `--timeout`, `BP_TIMEOUT`                      | Each request to the servers                |
| `BP_TOKEN`                                     | Noted when nothing is stored               |
