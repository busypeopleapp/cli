---
name: project-layout
description: Map of the packages and directories of bp, the BusyPeople command line app (cmd/bp, internal/app, commands, session, output, tui, complete, i18n, config, locales, packaging, tools). Use when looking for where something lives, deciding where new code belongs, or getting oriented in the codebase.
---

# Project layout

Packages marked *(planned)* don't exist yet: create them where shown when their milestone starts.

- `cmd/bp/`: the entry point. Only wires `app.Run` to the process (args, env, streams, signals, exit code) and hands it `commands.All()`.
- `internal/app/`: the root command (urfave/cli v3), every global flag, and the `State` that the global flags resolve to (locale, config folder, preferences, printer, workspace, timeout). Translates errors into exit codes (`internal/exitcode`). Prints the translated help, and gives list commands their flags (`ListFlags`, `ListOptionsOf`).
- `internal/commands/`: `All`, the list of the top-level commands, kept out of `internal/app` to avoid an import cycle.
- `internal/commands/<area>/`: one package per top-level command (`auth`, `home`, `notifications`, `reminders`, `search`, `open`, `docs` (with `folders`), `files`, `project-groups` as `projectgroups`, `projects`, `milestones` and `sprints` together in `planning`, `tasks`, `chat`, `chats`, `messages`, `poll`, `forms`, `calls`, `presence`, `calendar`, `events`, `me`, `members`, `groups`, `guests`, `integrations`, `admin`, `e2ee`, `workspace`, `config`, `alias`, `api`, `doctor`, `skill` and `licences` today), each exporting `Command(st *app.State) *cli.Command`, listed in `commands.All` (see the `cli-command` skill).
- `internal/config/`: the config folder (`--config-dir`, `BP_CONFIG_DIR`, `%AppData%\busypeople`, `$XDG_CONFIG_HOME/busypeople`, `~/.config/busypeople`) and `config.toml`, with the keys `bp config` sets (`Keys`, checked by `Load`); the cache folder (`CacheDir`).
- `internal/aliases/`: the user's shortcuts, expanded in the first argument by `app.Run` before parsing (`Expand`, shell-like `Split`).
- `internal/editor/`: the user's editor (`editor`, `VISUAL`, `EDITOR`, then `vi`), found and run on a file.
- `internal/richtext/`: the rich text a command sends, in Markdown, from `--body`, `--body-file` and `--editor`.
- `internal/download/`: what is downloaded, written to this computer: safe names, no silent replacement, whole files only.
- `internal/upload/`: files of this computer, or stdin, sent to the workspace or for a chat's message.
- `internal/botforms/`: the forms that the buttons of bots open: their routes, the answers of a step and what is wrong with them, on the server's own rules (`pkg/integration/forms`). `internal/formview/` asks their questions in the terminal, and prints them for scripts.
- `internal/live/`: runs a read each time the realtime socket announces a change, regularly without a socket (`bp msg ls -f`, `bp n watch`), or hands over its frames (`bp ev stream`).
- `internal/conversation/`: what the commands about messages share: their text for people, the buttons of bots under them, and the calls that send, change, vote on and mark them read.
- `internal/chatview/`: the full-screen chat client of `bp chat`.
- `internal/agenda/`: the events of the user's calendars over a day, a week or a month, in words and full screen (`bp calendar`, `bp events`).
- `internal/session/`: the workspaces registry (`workspaces.toml`), tokens by host in the OS keychain with a 0600 file fallback (`tokens/`), discovery (`/.well-known/busypeople.json`), the PKCE sign-in through the browser, session refresh, `pkg/api` clients.
- `internal/e2ee/`: this machine as a device of end-to-end encryption, on top of the server's `pkg/e2ee`: its keys and key packages, linking and restoring it, the key backup, safety codes, the groups of the private chats with their messages and files, and its encrypted store (`e2ee/` in the config folder), whose key is in the OS keychain or protected by a passphrase.
- `internal/private/`: the private chats for the rest of bp: opens the messages read from the API in place, seals what is posted, folds reactions, explains the errors of the encryption.
- `internal/httplog/`: the `--verbose` transport: requests and answers with their headers on stderr, secrets masked.
- `internal/browser/`: opens links in the user's browser (`BROWSER`, else the OS's opener).
- `internal/output/`: the output modes (interactive, plain, JSON, JSON Lines) behind one `Printer`: objects, lists, Markdown with the pager, progress, messages, `--jq` filtering.
- `internal/paging/`: lists fetched page by page through `Range` and `Content-Range`, for `--limit` and `--all`.
- `internal/tui/`: the theme (light or dark) and the shared Bubble Tea components: table, list changed from its keys (`Records`), pager, detail card, Huh forms and pickers, spinner and progress (`RunTask`).
- `internal/complete/`: completion values of flags and arguments, with descriptions (`Spec`, `Set`, `Install`), API values cached 60 s per workspace in `~/.cache/busypeople/completion` (`Cache`, `Cached`).
- `internal/images/`: terminal images. Today: `Detect`, the protocol and cell size (`bp doctor`). Views put `tea.Image` in `View.Images` (Bubble Tea v2.4 draws them); this package corrects Bubble Tea's protocol detection (stale `LC_TERMINAL`, VS Code), and, in M3, prints images outside views with `charmbracelet/x/ansi`'s kitty, iTerm2 and sixel encoders, and caches renditions in `~/.cache/busypeople/images`. No third-party image library (see the plan, #125).
- `internal/refs/`: references typed by users (project and group slugs, `#123`, members and `me`, milestones, sprints, boards, statuses, labels; later page paths and `#channel`), resolved through the API and completed.
- `internal/taskmeta/`: the task statuses and label categories of a project group or a project, the `statuses` and `labels` subcommands `bp pg` and `bp p` share.
- `internal/memberscmd/`: the add and remove subcommands of members and admins that `bp pg`, `bp p` and `bp g` share.
- `internal/callbots/`: the bots of the integrations in a call: who they are, and the `bots` subcommand `bp calls` and `bp events call` share.
- `internal/kanban/`: the board of a project's tasks: its columns, the moves the status graph allows, and the interactive kanban of `bp p boards show`.
- `internal/when/`: dates and times of flags (`--since 7d`, `--from yesterday`, `--to 2026-12-31`).
- `internal/apicmd/`: what `bp api` knows of the API: the index of its routes and schemas (built at run time from `pkg/api`'s embedded OpenAPI document, `api.OpenAPIJSON`), JSONC body templates, their checks, the editor loop.
- `internal/i18n/`: gettext locale (`Locale` interface, `Resolve` from `--lang`, `LC_ALL`, `LC_MESSAGES`, `LANG`).
- `internal/licences/`: the third-party packages bp ships, with the texts of their licenses, embedded by a generated file, and the rules that merge and filter them with the server's (`bp licences`).
- `internal/version/`: the version, set at link time.
- `internal/exitcode/`: the exit codes, the same for every command.
- `internal/e2e/`: the end-to-end tests (`make e2e`): bp beside the published web app and server, in Docker, in the same private chat.
- `internal/testhelpers/`: test-only helpers (`Locale`, `TUIEnv`, `Run`, `RunSystem`, `NewInstance` with `Handle` for API routes, `NewFakeTerminal`, `Editor`).
- `locales/`: gettext catalogs, embedded (`locales.Data`).
- `cmd/licences/`: writes that list (`make licences-generate`) and checks it (`make license-check`); the exceptions of the license tools are in its `reviewed.go`.
- `cmd/` tools, run with `go tool`: `analysis/funclayout` (custom vet), `githooks/commitmsg` and `githooks/precommit`, `xgettext`, `locales-update`; and `reference`, run by `make reference` and by the packaging.
- `scripts/completion/`: `make completion-check`, the completion run in real bash, zsh, fish and pwsh.
- `scripts/packages/`: `make packages-check`, the signed Linux packages installed from their repositories in Debian and Fedora containers, and the signed checksums.
- `third_party/glow/`: glow's `ui` and `utils` packages, patched until a glow release holds charmbracelet/glow#1112, with a `/` search in the pager, edit hooks (the document, one diagram or formula), and iTerm2 and sixel pictures, used through a `replace` in `go.mod` (see its README). A separate module: `./...`, lint and tests of bp leave it out (`cd third_party/glow && go test ./...`).
- `configs/`: golangci-lint, git-chglog and its changelog template.
- `packaging/`: GoReleaser (archives, deb/rpm through nfpm, checksums; the macOS binaries are not signed yet), `sign-windows.sh`, which signs `bp.exe` in its builds, `signing-key.sh`, which prepares the key of the rpm packages and the checksums, `sign-checksums.sh`, which signs the checksums, `busypeople.asc`, the public key, and `repository.sh`, which builds the signed apt and rpm repositories; the Homebrew, Scoop, winget and AUR files are written but not published yet.
- `docs/reference/`: the command reference, one page per top-level command, written by `make reference` from the command tree and committed. Never edit it. The man pages are written the same way when bp is packaged (`man/`, not committed).
- `.github/`: workflows, PR template, logo, and the scripts of the workflows: `release.sh`, `signed-commit.sh`, `create-tag.sh`, `check-dependencies.sh` (see [`next-branch`](../next-branch/SKILL.md)).
- `.git-templates/hooks/`: the git hooks (`make install-hooks`).
- `skills/`: these skills; `.claude/skills` links to them.

bp uses the server's public Go modules (`busypeople.tech/server/pkg/api`, later `pkg/realtime` and `pkg/e2ee`), never its `internal/` packages.
