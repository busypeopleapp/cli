---
name: cli-command
description: How to add or change a bp command. Covers where the command lives, its alias, arguments and flags, translated usages, the three output modes through the Printer, prompts and pickers in interactive mode only, dynamic completion, exit codes, the docs and the tests. Use when adding, renaming or changing any bp command, subcommand, flag or alias.
---

# Adding a bp command

The command reference, [`docs/reference`](../../docs/reference/README.md), lists every command with its alias, arguments and flags. Read the commands closest to yours first, and follow their names, aliases and flags.

## Where

- One package per top-level command: `internal/commands/<area>/` (e.g. `internal/commands/tasks`), exporting `Command(st *app.State) *cli.Command` (an `app.CommandFunc`). Add it to `All` in `internal/commands/commands.go`, which `cmd/bp` hands to `app.Run`. When `config.toml` is wrong, commands fail with `st.ConfigErr`; wrap the command in `app.Lenient(...)` only when it must run anyway (`bp doctor`).
- A subcommand is a `*cli.Command` in the same package, one file per subcommand when they grow (`list.go`, `show.go`...).
- Shared parsing of references (`#123`, slugs, members) goes in `internal/refs`, shared Bubble Tea components in `internal/tui`, never in a command package; the statuses and labels subcommands of project groups and projects come from `internal/taskmeta`. An argument or flag naming an object resolves it with `refs.New(st, ws, c)` (`Project`, `Task`, `Member`, `Milestone`...) and completes with the matching `refs.Complete...`; a command about one project takes `--project` (`refs.FlagProject`) and reads it with `refs.ProjectOf`, which falls back to the `default-project` preference.

## Declaring it

```go
func listCommand(st *app.State) *cli.Command {
	loc := st.Locale
	return complete.Set(&cli.Command{
		Name:      "list",
		Aliases:   []string{"ls"},
		Usage:     loc.Get("List the tasks of a project"),
		ArgsUsage: loc.Get("[project]"),
		Flags: []cli.Flag{
			&cli.IntFlag{Name: "limit", Aliases: []string{"L"}, Value: 30, Usage: loc.Get("maximum number of tasks")},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			// ...
		},
	}, complete.Spec{Args: []complete.Func{completeProjects(st)}})
}
```

- **Alias:** every command and subcommand has a short alias (`tasks` → `t`, `list` → `ls`, `workspace` → `ws`). Reuse the one other commands have for the same word, and check that it collides with no sibling.
- **Usages** (`Usage`, `ArgsUsage`, `Description`, flag usages) go through `loc.Get` with static literals (see the `i18n` skill). Commands, flags and values are never translated.
- **Global flags** (`--json`, `-n`, `-w`...) are read from `st`, never redeclared.
- **List commands** take `--limit` (`-L`), `--all`, `--sort`, `--desc`; rich text commands `--body` (`-b`), `--body-file` (`-F`), `--editor` (`-e`), declared by `richtext.Flags` and read by `richtext.Read`; commands about one object `--web` (`-W`).

## Output

Build a result value (a struct with `json` tags, the API's own type when it fits) and hand it to `st.Printer`. Never write to stdout directly, never branch on the mode in the command unless it opens a view:

| What                 | Call                                                                                                                                |
|----------------------|-------------------------------------------------------------------------------------------------------------------------------------|
| One object           | `Object(raw, fields)`                                                                                                               |
| A list               | `w := List(columns...).Empty(text)`, `w.Add(raw, cells...)`, `w.Close(ctx)`; the first column is the id (`--quiet` prints it alone) |
| Long text (Markdown) | `Markdown(ctx, raw, markdown)`: Glamour and the pager when interactive                                                              |
| A long task          | `pr := Progress(label, total)`, `pr.Add(n)` or `io.TeeReader(r, pr)`, `pr.Done()`                                                   |
| What the command did | `Message(raw, text)`: text on stderr, raw in the JSON modes                                                                         |
| A bare value         | `Value(raw, text)`: the text alone on stdout (a token), raw in the JSON modes                                                       |
| Something to act on  | `Notice(text)`: on stderr in every mode, even `--quiet` (the sign-in link)                                                          |
| A report of checks   | `Checks(ctx, columns, groups)`: sections of `output.Check` (id, status, label, detail, hint)                                        |

A body field the generated client types as a pointer without `omitempty` goes out as `null` when nil. Where the route reads `null` as a change ("null removes the due date", "null moves the task to todo"), send only the fields given: marshal a `map[string]any` and call the route's `...WithBodyWithResponse` (`bp ms update`, `kanban.PositionBody`).

A list command declares `app.ListFlags(loc, sortable...)`, reads them with `app.ListOptionsOf(loc, cmd, sortable...)`, and fetches with `paging.Fetch`, reading each answer with `paging.Body(res.JSON200, res.JSON206)` (the server answers 206 for a part of a list), which hands each item to the `ListWriter` as its page arrives (`--json --all` still prints one array).

- **Interactive** (terminal, no `-n`): Bubble Tea views from `internal/tui` may open; a command that creates something (or otherwise needs values) run **without any argument** opens a form, a destructive command asks for confirmation with `st.Confirm(ctx, question)`, which prompts here, returns nil with `--yes`, and is a usage error in plain and JSON modes without it. Get their `tui.Env` from `st.Printer.Views()`: when it says no, there is no prompt (usage error, or `--yes` needed).
- **Forms:** read the arguments with `args, err := st.Args(ctx, cmd, fields...)` instead of `cmd.Args()`. With no argument and in interactive mode, it asks for each `app.Field` in one form: a positional argument (no `Flag`), or a flag's value (`Flag`, skipped when given; the answer is set on the flag, so the rest of the action reads flags as usual). `Required` refuses an empty answer, `Long` asks for Markdown, `Path` for a file of this computer (matches shown, Tab completes, `~` replaced), `Choices` or `Complete` (the field's completion, the same `refs.Complete...`) make it a choice, `NewPage` asks it once the fields before it are set (statuses of the project just chosen), `Lines` asks for a list (one item a line), `Check` refuses a wrong answer on the spot, `Skip` leaves it out (a project already known). Given at least one argument, or in plain and JSON modes, the form never opens and the command checks its arguments as before: `bp pg create my-group` stays a one-liner.
- **Plain** (`-n`, `CI`, no terminal): no prompt ever. A missing argument is a `UsageError` (exit 2); a destructive command needs `--yes`.
- **JSON / JSON Lines** (`--json`, `--jq`, `--jsonl`): the raw value, stable field names; it is an API for scripts.

A command that calls the API gets the workspace and its client from `ws, c, err := st.Session(ctx, ref)` (`ref` its workspace argument, empty for `--workspace` or the current one): it handles `BP_TOKEN` and the daily refresh. Hand an API error to `st.APIError(ws, err)`, which gives it its exit code (3 not signed in, 4 not found, 5 forbidden, 6 conflict, 7 server too old) and a message that says what to do. Other errors the user reads use `loc.Errorf`, with `exitcode.New(code, err)` for their code.

## Completion

Every argument and flag value that names an object completes, each value with a description (`#124  Write the notes (In progress)`). Wrap the command literal in `complete.Set(cmd, complete.Spec{...})`:

- `Flags`, by flag name: `complete.Words(...)` or `complete.Static(...)` for enums (`app.ListCompletions(sortable...)` gives `--sort`'s); a flag's completion also serves the subcommands, which inherit the flag.
- `Args`, by position, and `Rest` past them: API values through `complete.Cached(st.Cache, workspace, key, fetch)`, cached 60 s per workspace. A `Func` gets 2 s; an error or a timeout prints nothing, so the shell stays silent without a session or network.

Don't set `ShellComplete` yourself: `app.New` installs one on every command (`complete.Install`), which prints the flag's values, or the argument's values, then the subcommands and flags. After changing completion, `make completion-check` runs it in real bash, zsh, fish and pwsh (add a line to `scripts/completion/cases.txt` and `expected.txt` for a new kind of completion), and `scripts/completion/names.exp` checks completion on names in an interactive zsh and bash (with `expect`).

## Before finishing

1. `make i18n-update`, then fill `locales/fr_FR/default.po`.
2. Tests (see the `go-testing` skill): the command through `testhelpers.Run` against an `httptest` server, golden files for plain and JSON, completion values.
3. The package README (see the `package-readme` skill), and `make generate`, which rewrites the command reference.
4. `make lint` and `make test`.
