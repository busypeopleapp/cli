# config

`bp config`: lists, reads, sets and edits the preferences of `config.toml` (see [`config`](../../config/README.md) for the file and its keys). It runs even when `config.toml` is wrong (`app.Lenient`), since it is how the file gets fixed.

## Usage

```go
commands := []app.CommandFunc{config.Command}
```

- **Keys:** `editor`, `pager`, `output` (`interactive`, `plain`, `json`, `jsonl`), `theme` (`light`, `dark`), `images` (`kitty`, `iterm`, `sixel`, `blocks`), `default-project` (a project's slug, for the commands that take `--project`; completed with the workspace's projects), `device-name` (the name of this machine in my sessions; `none` sends none). Aliases are `bp alias`'s.
- **set and unset** load `config.toml`, change one key and write it again: comments and the order of the file are lost. A value a key doesn't take is a usage error (exit code 2); a broken file is an error that points to `bp config edit`.
- **Form:** run without arguments in interactive mode, `set` opens a form (`app.State.Args`): the key, among the preferences, then its value. With its arguments, or in plain and JSON modes, nothing is asked.
- **edit** creates the file when there is none, opens it in the editor (see [`editor`](../../editor/README.md)) and tells what is wrong in it once the editor quits.
- **JSON:** `list` gives `[{key, value}]` (`Preference`), `get` and `set` give `{key, value}`, `path` gives `{path}`. An empty value is the default.

## Commands

| Command           | Alias | Arguments, flags | Does                                             |
|-------------------|-------|------------------|--------------------------------------------------|
| `bp config`       | `cfg` |                  | Read and change the preferences of `config.toml` |
| `bp config list`  | `ls`  |                  | Keys, values and what each does                  |
| `bp config get`   |       | `<key>`          | A key's value, empty for the default             |
| `bp config set`   |       | `<key> <value>`  | Sets a key                                       |
| `bp config unset` |       | `<key>`          | Back to the default                              |
| `bp config path`  |       |                  | The config folder                                |
| `bp config edit`  |       |                  | Opens `config.toml` in the editor                |

Keys complete with what each does, and `set` completes the values of keys that take a list.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`config`](../../config/README.md), [`editor`](../../editor/README.md).

## Configuration

| Source                                 | Does                           |
|----------------------------------------|--------------------------------|
| `--config-dir`, `BP_CONFIG_DIR`        | The folder of `config.toml`    |
| `editor`, then `VISUAL`, then `EDITOR` | The editor of `bp config edit` |
