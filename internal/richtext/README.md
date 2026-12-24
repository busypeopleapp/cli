# richtext

Reads the rich text a command sends, in Markdown: a task's description and comments now, later pages and messages. Every such command takes the same three flags. Also turns ProseMirror content, such as a block of a page, into plain text.

## Usage

```go
Flags: append(flags, richtext.Flags(st)...),
// ...
text, given, err := richtext.Read(ctx, st, cmd, current) // current: what the editor opens on
```

| Function / value                         | Does                                                                                                                               |
|------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------|
| `Flags`                                  | `--body` (`-b`), `--body-file` (`-F`, `-` for stdin) and `--editor` (`-e`)                                                         |
| `Given`                                  | Whether the command got one of them                                                                                                |
| `Read`                                   | The text they give: `given` is false without one, and more than one is a usage error                                               |
| `Edit`                                   | Opens the editor on `current`, for a command that needs text and got no flag                                                       |
| `BlockEditor`                            | Opens the editor on the source of a diagram or formula (`.mmd`, `.tex`); nil when the user set none, where `Edit` falls back to vi |
| `PlainText`                              | The text of a ProseMirror document: paragraphs, line breaks, `@mentions`, lists, quotes                                            |
| `FlagBody`, `FlagBodyFile`, `FlagEditor` | The flags' names, for forms (`app.Field.Flag`)                                                                                     |
| `Piped`, `ReadStdin`                     | Whether stdin gives data (not a terminal nor `/dev/null`), and its text                                                            |
| `Stdin`                                  | `-`, the `--body-file` of stdin                                                                                                    |

The editor opens a temporary `.md` file holding `current`, through [`editor`](../editor/README.md), and the text is what the file holds when it quits; the caller compares it with `current` to know whether anything changed.

## Dependencies

[`app`](../app/README.md), [`editor`](../editor/README.md).

## Configuration

| Source                  | Does                     |
|-------------------------|--------------------------|
| `editor` of config.toml | The editor of `--editor` |
| `VISUAL`, then `EDITOR` | The editor, when not set |
