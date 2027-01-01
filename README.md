<p align="center">
  <picture>
    <source media="(max-width: 600px)" srcset=".github/assets/banner-mobile.gif">
    <img src=".github/assets/banner.gif" alt="bp in a terminal: move a task on the Kanban board, complete it, and chat with the team, live">
  </picture>
</p>

# bp, the BusyPeople command line app

`bp` lets you work with any BusyPeople instance from the terminal: everything the web app does (projects, tasks, pages, chats, calendars, files), the administration of a workspace or an instance, and the raw REST API, with:

- a rich terminal UI by default (Bubble Tea), plain text with `--non-interactive`, and `--json`, `--jq` or `--jsonl` for scripts;
- a short alias for every command (`bp auth workspace` → `bp a ws`);
- completion of commands, flags and real values from your workspace, in bash, zsh, fish and PowerShell;
- English and French, from `--lang`, `LC_ALL`, `LC_MESSAGES` or `LANG`.

It covers:

- **My day:** home, notifications, reminders, search, and my profile and sessions
- **Work:** projects, kanban boards, milestones, sprints and tasks
- **Pages:** pages with their folders, versions, comments and access, and files
- **Chats:** channels and messages, full screen and live, polls, calls and the forms of bots, end-to-end encrypted chats included
- **Calendars:** my agenda, events, invitations and free time
- **Administration:** a workspace (members, groups, guests, integrations) or a whole instance (workspaces, users, plans, storages, settings)
- **Scripts and agents:** any route of the API, realtime events, and a skill for coding agents

The [command reference](docs/reference/README.md) lists every command.

> [!NOTE]
> Until v1.0.0, commands and flags can still change.

## Install

From source, with Go (the version in [`go.mod`](go.mod)) and make:

```sh
git clone https://github.com/busypeopleapp/cli.git
cd cli
make install   # builds bp into $GOBIN
```

~~`go install busypeople.tech/cli/cmd/bp@latest`~~: not available yet. Go refuses to install a module whose `go.mod` has a `replace`, and bp uses a [patched copy of glow](third_party/glow/README.md) that way. `busypeople.tech/cli` doesn't point to this repository yet either.

Each [release](https://github.com/busypeopleapp/cli/releases/latest) has files for Linux (archives, deb and signed rpm packages), Windows (archives with a signed `bp.exe`) and macOS (archives). winget, Scoop and AUR come later.

On macOS and Linux, [our Homebrew tap](https://github.com/busypeopleapp/homebrew-tap) installs bp, with its man pages and completions. `brew upgrade` updates it:

```sh
brew install busypeopleapp/tap/bp
```

On Linux, the apt and rpm repositories of [packages.busypeople.app](https://packages.busypeople.app) install bp, and update it with the rest of the system. A new release is there within a few hours.

Debian and Ubuntu:

```sh
sudo install -d /etc/apt/keyrings
sudo curl -fsSL -o /etc/apt/keyrings/busypeople.asc https://packages.busypeople.app/busypeople.asc
sudo curl -fsSL -o /etc/apt/sources.list.d/busypeople.sources https://packages.busypeople.app/deb/busypeople.sources
sudo apt update
sudo apt install bp
```

Fedora:

```sh
sudo curl -fsSL -o /etc/yum.repos.d/busypeople.repo https://packages.busypeople.app/rpm/busypeople.repo
sudo dnf install bp
```

The macOS binary is not signed by Apple yet, so macOS blocks it when a browser downloaded it (not when Homebrew installed it). Check its attestation (below), then allow it:

```sh
xattr -d com.apple.quarantine ./bp
```

Each file of a [release](https://github.com/busypeopleapp/cli/releases) has an attestation that this repository's workflow built it. The [GitHub CLI](https://cli.github.com) checks it:

```sh
gh attestation verify bp_1.2.3_linux_amd64.tar.gz --repo busypeopleapp/cli
```

Without it, check the signature of `checksums.txt` (releases after v0.1.1) with [our public key](packaging/busypeople.asc), then the files you downloaded against it:

```sh
curl -fLO https://raw.githubusercontent.com/busypeopleapp/cli/main/packaging/busypeople.asc
gpg --import busypeople.asc
gpg --verify checksums.txt.asc checksums.txt
sha256sum --ignore-missing -c checksums.txt
```

`gpg` must say `Good signature` and show the primary key fingerprint `704F 9F52 8724 A6DC EF9E 1635 D7BD 9652 A5F8 29CE`. It also warns that the key is not certified: it only means that you haven't marked it as trusted yourself.

## Use

```sh
bp --help                 # commands and global flags
bp auth workspace team.example.com   # sign in, through the browser
bp auth status            # who and where you are
bp pg ls                  # the project groups; bp pg st ls engineering: their task statuses
bp p ls --mine            # my projects; bp p act store --since 7d: what happened this week
bp p b show store         # the kanban of store: move cards with keys
bp sp show --project store   # the current sprint and its tasks; bp ms ls: the milestones
bp home                   # what needs me, my first tasks and my next events
bp n ls -u                # my unread notifications
bp n watch                # the new ones as they come
bp rem add "tomorrow 9:00" Call the bank   # a reminder; bp rem ls --state overdue
bp me                     # my profile; bp me ss ls: where I am signed in
bp mb invite "Ada Lovelace <ada@example.com>"   # someone new in the workspace
bp g create Design -m ada@example.com   # a group of members; bp g members add Design bob@example.com
bp chat                   # my chats, full screen and live; bp c general: one of them
bp ev create "Launch review" --start "friday 14:00" --attendee bob@example.com
bp cal                    # my agenda this week; bp cal free bob@example.com: when we are both free
bp s release plan         # tasks, pages and messages found
bp t mine                 # my open tasks; bp t show 124: one of them
bp version --json         # version, as JSON
source <(bp completion zsh)
bp doctor                 # checks the setup: config, sessions, servers, clock, completion, terminal
bp config set theme dark  # preferences: editor, pager, output, theme, images
bp alias set who "auth status"   # then bp who runs bp auth status
bp api ws GET /projects --paginate   # any route of the API, with your session
bp skill add              # teach your coding agent (Claude Code, Codex, Cursor...) to use bp
```

### Sign in

`bp auth workspace team.example.com` opens the workspace's sign-in page in your browser, where any sign-in method of the workspace works, second factor included; bp gets the session once you signed in. Over SSH or in a container, `--no-browser` prints the link to open on any device, then asks for the code the page shows. `bp auth instance example.com` signs in to the instance's administration. Sessions last 31 days without use; tokens are kept in the OS keychain (or `tokens/` in the config folder when there is none). Any command refreshes a session older than a day, so one used at least once a month never ends. `bp auth list`, `use`, `status`, `refresh`, `logout` and `token` manage them.

In scripts and CI, `BP_TOKEN` (a session's token, from `bp auth token`) and `BP_WORKSPACE` (the workspace's address) stand in for a sign-in: nothing is stored.

### Completion

`bp completion bash|zsh|fish|pwsh` prints the script of a shell; `bp completion --help` says where to load it (bash: `eval "$(bp completion bash)"` in `~/.bashrc`; zsh with oh-my-zsh: save it as `$ZSH_CUSTOM/plugins/bp/_bp` and add `bp` to `plugins=(...)`). `bp doctor` tells whether your shell loads it. Commands, flags and values complete, with their descriptions; values from your workspace are cached for a minute in `~/.cache/busypeople` (`BP_CACHE_DIR`, `XDG_CACHE_HOME`).

### Documentation

The guides of bp, with examples, are on [docs.busypeople.app](https://docs.busypeople.app/en/cli/what-is-bp) ([en français](https://docs.busypeople.app/fr/cli/what-is-bp)). Every `--help` ends with the link.

### Command reference

[docs/reference](docs/reference/README.md) describes every command, with its flags. The packages also install man pages: `man bp`, `man bp-tasks`.

### Global flags

| Flag                   | Short | Environment                     | Does                                                                                                              |
|------------------------|-------|---------------------------------|-------------------------------------------------------------------------------------------------------------------|
| `--workspace <ref>`    | `-w`  | `BP_WORKSPACE`                  | Workspace to use for this command, instead of the current one                                                     |
| `--config-dir <dir>`   |       | `BP_CONFIG_DIR`                 | Config and tokens folder                                                                                          |
| `--json`               |       |                                 | JSON output; implies `--non-interactive`                                                                          |
| `--jq <expr>`          |       |                                 | Filters the JSON output; implies `--json`                                                                         |
| `--jsonl`              |       |                                 | JSON Lines, one object per line as soon as it arrives                                                             |
| `--non-interactive`    | `-n`  | `BP_NON_INTERACTIVE`, `CI`      | No UI, no prompts, plain text                                                                                     |
| `--verbose`            | `-v`  | `BP_VERBOSE`                    | Requests and answers with their headers (stderr)                                                                  |
| `--quiet`              | `-q`  |                                 | Only the essential output                                                                                         |
| `--yes`                | `-y`  |                                 | Answers yes to confirmations                                                                                      |
| `--no-color`           |       | `NO_COLOR`                      | No colors                                                                                                         |
| `--lang <locale>`      |       | `LC_ALL`, `LC_MESSAGES`, `LANG` | Language of bp (en, fr)                                                                                           |
| `--no-images`          |       | `BP_NO_IMAGES`                  | Text placeholders instead of images                                                                               |
| `--timeout <duration>` |       | `BP_TIMEOUT`                    | Request timeout, 30s by default; of a transfer, how long nothing moves                                            |
| `--device-name <name>` |       | `BP_DEVICE_NAME`                | Name of this machine in my sessions, its host name by default (or `bp config set device-name`); `none` sends none |
| `--version`            |       |                                 | Version of bp                                                                                                     |

### Config folder

`~/.config/busypeople` on Linux and macOS (`$XDG_CONFIG_HOME/busypeople` when set), `%AppData%\busypeople` on Windows, or the folder given with `--config-dir`. It holds `config.toml` (preferences), `workspaces.toml` (the workspaces you signed in to) and, when the OS has no keychain, `tokens/`.

### Exit codes

| Code | Meaning                               |
|------|---------------------------------------|
| 0    | Success                               |
| 1    | Error                                 |
| 2    | Wrong command line                    |
| 3    | Not signed in, or the session expired |
| 4    | Not found                             |
| 5    | Forbidden                             |
| 6    | Conflict                              |
| 7    | Server too old for this command       |

## Contribute

See [`CONTRIBUTING.md`](CONTRIBUTING.md). Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md); security issues go through the [security policy](SECURITY.md).

### The next branch

`next` gathers the next release, and `main` only holds released code. Branch from `next` and open your pull request into it; only a hotfix starts from `main`. Merging into `next` releases nothing. See [CONTRIBUTING.md](CONTRIBUTING.md#releases) for releases, and the [`next-branch` skill](skills/next-branch/SKILL.md) for a summary, with the versions of our other modules each branch accepts.

## How it's built

[Our technical blog](https://blog.busypeople.app/en/) tells how BusyPeople is built, with its code.

## License

[MIT](LICENSE.md).
