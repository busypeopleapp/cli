# editor

Finds and runs the user's text editor: for `bp config edit`, `bp doctor`'s editor check, and the rich text of `-e` ([`richtext`](../richtext/README.md)).

## Usage

```go
line, from := editor.Find(cfg.Editor, os.Getenv)  // "code --wait", "$VISUAL"
err := editor.Run(ctx, line, path, os.Stdin, os.Stdout, os.Stderr)
```

| Function / value | Does                                                                                                             |
|------------------|------------------------------------------------------------------------------------------------------------------|
| `Find`           | The editor's command line and where it comes from; `from` is empty for the fallback (`vi`, `notepad` on Windows) |
| `Run`            | Splits the line on spaces, looks the program up in `PATH`, opens the file with it and waits for it to quit       |
| `ErrNoEditor`    | An empty command line, or a program not found                                                                    |

## Dependencies

None.

## Configuration

| Source                  | Does                     |
|-------------------------|--------------------------|
| `editor` of config.toml | The editor, first        |
| `VISUAL`, then `EDITOR` | The editor, when not set |
