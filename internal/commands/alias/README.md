# alias

`bp alias`: the user's shortcuts, saved in the `[aliases]` table of `config.toml` and expanded when bp starts (see [`aliases`](../../aliases/README.md)).

## Usage

```go
commands := []app.CommandFunc{alias.Command}
```

- `bp alias set mine "tasks ls --assignee me"` makes `bp mine --all` run `bp tasks ls --assignee me --all`. Words given apart (`bp alias set mine tasks ls`) are joined, quoted where needed.
- **Refused** (exit code 2): the name of a command (`help` and `completion` included), a name other than letters, digits, `-` and `_`, an expansion with a quote left open.
- **Form:** run without arguments in interactive mode, `set` opens a form (`app.State.Args`): name and expansion. With its arguments, or in plain and JSON modes, nothing is asked.
- Only the first argument of bp is expanded, and only once: an alias can't stand for another.
- **JSON:** `set` gives `{name, expansion}`, `ls` gives `[{name, expansion}]` (`Alias`), `rm` gives `{name}`.

## Commands

| Command        | Alias    | Arguments, flags     | Does                   |
|----------------|----------|----------------------|------------------------|
| `bp alias`     |          |                      | Manage your shortcuts  |
| `bp alias set` |          | `<name> <expansion>` | Creates or changes one |
| `bp alias ls`  | `list`   |                      | The aliases, by name   |
| `bp alias rm`  | `remove` | `<name>`             | Removes one            |

`rm` completes the names of the aliases, with their expansion.

## Dependencies

[`aliases`](../../aliases/README.md), [`app`](../../app/README.md), [`complete`](../../complete/README.md), [`config`](../../config/README.md).

## Configuration

| Source                          | Does                        |
|---------------------------------|-----------------------------|
| `--config-dir`, `BP_CONFIG_DIR` | The folder of `config.toml` |
