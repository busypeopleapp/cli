# complete

Gives bp's shell completion its values: the values of flags and positional arguments, each with a description. urfave/cli prints the subcommands and flags and ships the scripts (`bp completion bash|zsh|fish|pwsh`); this package adds the values, from fixed lists or from the API through a cache, and stays silent when they can't be had (no session, no network, slow server).

## Usage

A command says what completes with `Set`, around its literal:

```go
return complete.Set(&cli.Command{
	Name:  "view",
	Flags: []cli.Flag{&cli.StringFlag{Name: "status"}},
	// ...
}, complete.Spec{
	Flags: map[string]complete.Func{"status": complete.Words("open", "done")},
	Args: []complete.Func{complete.Cached(st.Cache, func() string { return st.Workspace }, "tasks", func(ctx context.Context, cmd *cli.Command) ([]complete.Value, error) {
		// fetch the tasks, return {Value: "#124", Description: "Write the notes (In progress)"}...
	})},
})
```

`app.New` then calls `Install`, which gives every command of the tree that has no `ShellComplete` of its own this completion:

1. The shells pass the words before the cursor, and the word being typed only when it starts with `-`. When the last word is a flag that takes a value (on the command or a parent: flags are inherited, and so are their completions), its values are printed, or nothing, so that bash and zsh complete file names.
2. Otherwise the values of the next positional argument (`Args` by position, then `Rest`), followed by urfave/cli's subcommands and flags (the backquotes of flag placeholders removed).

A `Func` gets `DefaultTimeout` (2 s) to answer; an error or a timeout prints nothing.

3. The scripts of bash, zsh and pwsh (patched by [`app`](../app/README.md)) pass the word being typed in `BP_COMPLETION_WORD` (`WordEnv`) and no longer filter what bp prints: bp keeps the values that `Match` it, those that start with it, else those whose value or description contains it, case ignored. `bp d access get mobi<Tab>` offers the id of `projects/Mobile apps/plan`. Without the variable (an older script) every value is printed and the shell filters them; fish does so by itself, on the descriptions too when no value starts with the word.

| Function / type    | Does                                                                      |
|--------------------|---------------------------------------------------------------------------|
| `Value`            | A word and its description                                                |
| `Func`             | The values of a flag or an argument, for the command being completed      |
| `Spec`             | The completions of a command: `Flags` by name, `Args` by position, `Rest` |
| `Set`              | Attaches a `Spec` to a command (in its `Metadata`)                        |
| `Install`          | Sets the completion of every command of the tree                          |
| `Handler`          | That completion, for a command added later (urfave/cli's `completion`)    |
| `Words`, `Static`  | Fixed values, without or with descriptions                                |
| `Union`            | The values of several `Func`s, in order; one that fails adds nothing      |
| `Print`, `Parse`   | Writes values as `value:description` lines, `:` escaped; reads them back  |
| `Match`, `WordEnv` | The values matching the word being typed, and the variable that holds it  |
| `Cache`            | API values per workspace, fresh for `TTL` (60 s), stale ones on failure   |
| `Cached`           | A `Func` that goes through a `Cache`                                      |

### Cache

`Cache.Load(ctx, workspace, key, fetch)` returns the values of `key` while they are fresh (`DefaultTTL`, 60 s), else fetches them again; when the fetch fails, the old values are returned, and the error only when there are none. Each workspace has its folder under `Dir` (`Clear` removes it on sign-out); file names are hashes of the workspace and the key, files are 0600 and replaced atomically. A nil `Cache` or an empty `Dir` fetches every time.

### Shells

The completion was checked in bash 3.2 (macOS) and 5.3, zsh 5.9 (with compsys), fish 3.7 and PowerShell 7. Notes:

- bash 3.2 can't `source <(…)`: load the script with `eval "$(bp completion bash)"`, as `bp completion --help` says.
- oh-my-zsh takes the zsh script as a completion-only custom plugin: `$ZSH_CUSTOM/plugins/bp/_bp`, with `bp` in `plugins=(...)`; it puts the folder on `fpath` before `compinit`.
- bash shows the descriptions on the second Tab only (a list of `value  -- description`). With several values matched by name, the word typed stays (their ids share their start, which bash would put in its place), and a second Tab lists them; bash 3.2 lists the word among them, without descriptions. zsh shows a menu of them instead, the first inserted, Tab going to the next.
- fish doesn't complete file names for bp (urfave/cli's script uses `complete -f`), so `--config-dir <Tab>` offers nothing there.
- PowerShell needs the script saved as `bp.ps1`: it takes the command name from the file name. With several values matched by name, PSReadLine's `Complete` (Tab outside Windows) may still put their common start in place of the word: not checked in an interactive pwsh yet.
- `--flag=value` is not completed: bash splits the word at `=`.

## Dependencies

None of bp's packages. The cache folder comes from [`config.CacheDir`](../config/README.md), given by [`app`](../app/README.md).
