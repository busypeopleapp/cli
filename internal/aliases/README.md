# aliases

Expands the user's shortcuts, saved by `bp alias` in the `[aliases]` table of `config.toml`: `bp mine` runs what `mine` stands for, followed by the words typed after it.

## Usage

```go
args, err := aliases.Expand(os.Args, at, cfg.Aliases, isCommand)  // only os.Args[at], only once
words, err := aliases.Split(`tasks ls --title "two words"`)    // shell-like words
ok := aliases.ValidName("mine")
```

| Function / value   | Does                                                                                                                 |
|--------------------|----------------------------------------------------------------------------------------------------------------------|
| `Expand`           | Replaces an argument by its alias's words, unless a command has that name; the words are not expanded again          |
| `Split`            | Splits an expansion as a shell does: spaces, single and double quotes, backslash escapes (not between single quotes) |
| `ValidName`        | Letters, digits, `-` and `_`, not starting with `-` or `_`                                                           |
| `ErrUnclosedQuote` | An expansion with a quote or a backslash left open                                                                   |

`app.Run` expands the first argument that is no global option nor its value, before it parses anything, so flags, completion and help work on the expanded line. A broken alias stops bp with exit code 2.

## Dependencies

None.

## Configuration

| Key in `config.toml` | Does              |
|----------------------|-------------------|
| `[aliases]`          | Name to expansion |
