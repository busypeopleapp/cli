# bp command reference

Generated from the commands of bp by `make reference`: don't edit it. `bp <command> --help` says the same, in your language.

| Command | Alias | Does |
|---|---|---|
| [`bp version`](bp-version.md) |  | Print the version of bp |
| [`bp auth`](bp-auth.md) | `a` | Sign in to workspaces and manage their sessions |
| [`bp home`](bp-home.md) | `h` | What needs me, my tasks and my next events |
| [`bp notifications`](bp-notifications.md) | `n`, `inbox` | My inbox: what happened that concerns me |
| [`bp reminders`](bp-reminders.md) | `rem` | My reminders, and those I set for others |
| [`bp search`](bp-search.md) | `s` | Search tasks, pages and messages together |
| [`bp open`](bp-open.md) | `o` | Open a task, page, project, chat or event in the browser |
| [`bp docs`](bp-docs.md) | `d` | Read and write the pages |
| [`bp folders`](bp-folders.md) | `fd` | Create and arrange the folders of the pages |
| [`bp files`](bp-files.md) | `f` | List, upload and download the files of the workspace |
| [`bp project-groups`](bp-project-groups.md) | `pg` | Manage the project groups |
| [`bp projects`](bp-projects.md) | `p` | Manage the projects |
| [`bp milestones`](bp-milestones.md) | `ms` | Manage the milestones of a project |
| [`bp sprints`](bp-sprints.md) | `sp` | Show and close the sprints of a project |
| [`bp tasks`](bp-tasks.md) | `t` | Manage the tasks of the projects |
| [`bp chat`](bp-chat.md) | `c` | Chat full screen: my chats, their messages and threads, live |
| [`bp chats`](bp-chats.md) | `ch` | List and manage the chats: channels, groups, topics and direct chats |
| [`bp messages`](bp-messages.md) | `msg` | Read, follow, send and search the messages of the chats |
| [`bp poll`](bp-poll.md) |  | Create polls in the chats, vote on them and close them |
| [`bp forms`](bp-forms.md) | `fm` | Show, submit and cancel the forms that the buttons of bots open |
| [`bp calls`](bp-calls.md) |  | See the calls of the chats, end them, invite guests and bots |
| [`bp presence`](bp-presence.md) |  | See who is there, and set my status |
| [`bp calendar`](bp-calendar.md) | `cal` | My agenda, and the calendars |
| [`bp events`](bp-events.md) | `ev` | The events of the calendars, and my invitations |
| [`bp me`](bp-me.md) |  | Show my profile, and manage my account: password, second factors, sessions, apps, data |
| [`bp e2ee`](bp-e2ee.md) | `enc` | End-to-end encryption: this machine, my other devices, the key backup, verified people |
| [`bp workspace`](bp-workspace.md) | `wsp` | Manage the workspace |
| [`bp members`](bp-members.md) | `mb` | List the members of the workspace, invite, change and remove them |
| [`bp groups`](bp-groups.md) | `g` | List the groups of members, and manage them |
| [`bp guests`](bp-guests.md) |  | List the guests of the workspace, and revoke them |
| [`bp integrations`](bp-integrations.md) | `int` | List the integrations of the workspace, add and manage them |
| [`bp admin`](bp-admin.md) | `adm` | Administer an instance: its workspaces, its users, its plans, its storages, its settings and the servers of its calls |
| [`bp config`](bp-config.md) | `cfg` | Read and change the preferences of config.toml |
| [`bp alias`](bp-alias.md) |  | Manage your shortcuts of bp commands |
| [`bp api`](bp-api.md) |  | Call any route of the API |
| [`bp doctor`](bp-doctor.md) |  | Check the setup of bp: config, sessions, servers, completion, terminal, editor |
| [`bp skill`](bp-skill.md) | `sk` | Install the bp skill for coding agents (Claude Code, Codex, Cursor...) |
| [`bp licences`](bp-licences.md) | `licenses` | The packages BusyPeople is made with, and their licenses |

Every command takes the global flags.

**Global flags**

| Flag | Does |
|---|---|
| `--workspace, -w <workspace>` | workspace to use for this command, instead of the current one [$BP_WORKSPACE] |
| `--config-dir <folder>` | config and tokens folder (default ~/.config/busypeople) [$BP_CONFIG_DIR] |
| `--json` | JSON output; implies --non-interactive |
| `--jq <expression>` | filters the JSON output with a jq expression; implies --json |
| `--jsonl` | JSON Lines output, one object per line as soon as it arrives; implies --non-interactive |
| `--non-interactive, -n` | no UI, no prompts, plain text [$BP_NON_INTERACTIVE] |
| `--verbose, -v` | requests and answers with their headers, debug logs (stderr) [$BP_VERBOSE] |
| `--quiet, -q` | only the essential output (ids, no headers) |
| `--yes, -y` | answers yes to confirmations |
| `--no-color` | no colors (NO_COLOR is honored too) |
| `--lang <language>` | language of bp (en, fr); LC_ALL, LC_MESSAGES, LANG otherwise |
| `--no-images` | text placeholders instead of images [$BP_NO_IMAGES] |
| `--timeout <duration>` | request timeout, as a duration (45s, 2m) (default: 30s) [$BP_TIMEOUT] |
| `--device-name <name>` | name of this machine in my sessions (default: its host name); none sends none [$BP_DEVICE_NAME] |
| `--version` | prints the version of bp |
