---
name: bp
description: Work in a BusyPeople workspace from the terminal with bp, the BusyPeople command line app - tasks, projects, pages, chats, calendars, members, and any route of the BusyPeople API. Use whenever the user asks to read or change something in BusyPeople (their tasks, a project, a page, a message, an event), to script BusyPeople, or to call its API.
---

# bp, the BusyPeople command line app

bp reaches the user's BusyPeople workspaces with the session they signed in with. Every command, its aliases and its flags are in [references/commands.md](references/commands.md), written from the bp installed here. Prefer them; `bp api` is for what none of them does: it calls any route of the API.

## Always

- **Run without prompts, in English, with JSON out:** add `-n --json --lang en` (or `--jsonl` for long lists, one object per line). Never run bp without `-n`: an interactive view or prompt would wait for input forever.
- **Check the session first:** `bp auth status -n --json`. When nothing is signed in, or the session ended (exit code 3), ask the user to run `bp auth workspace <address>` themselves: signing in opens their browser.
- **Pick the workspace:** commands use the current workspace; `-w <host>` (or `BP_WORKSPACE`) picks another for one command. `bp auth ls -n --json` lists them.
- **Read exit codes:** 0 done, 1 failed, 2 wrong command line, 3 not signed in, 4 not found, 5 forbidden, 6 conflict, 7 server too old for this bp. The error is on stderr.

## References

Commands take objects as a person types them:

| Object | Typed as |
| --- | --- |
| Project, project group | slug (`store`) or id |
| Task | number in the workspace: `124`, or `'#124'` in quotes, as a shell reads a bare `#` as a comment |
| Milestone, board, status | name, case ignored (`"M1 auth"`), or id; within `--project` |
| Sprint | number, or `current`; within `--project` |
| Label | `category::value` (`priority::high`), or a value only one category has; within `--project` |
| Member | `me`, an email, an id, or a name only one member has |
| Page, folder | path from the root (`"Specs/Roadmap"`), case ignored, or id |
| Chat | name (`general`), `@ada@example.com` for a direct chat, a task's number for its topic, or id |
| Event | id, from `bp events ls` |
| Day, moment | `2026-12-31`, `tomorrow`, `friday`, `+2w`; `"tomorrow 14:00"`, `in 2h` |

`--project` defaults to the `default-project` preference (`bp config get default-project`). A name several objects share is refused (exit 2) with their ids: use one.

## Safety

- **Ask before changing or deleting:** creating, changing, posting and deleting act as the user, and others see the result. Say what you are about to do and wait for the user's yes before any command that writes, unless they asked for exactly that.
- **Destructive commands need `--yes`:** without a terminal, bp refuses them instead of asking. Add `--yes` only after the user agreed.
- **Never print or copy tokens:** not from `bp auth token`, `BP_TOKEN`, `BP_E2EE_PASSPHRASE`, the keychain or the config folder. Don't add `--verbose` to output you show or save: it shows request headers (the token is masked, but other headers are not).

## Recipes

| To | Run |
| --- | --- |
| List my open tasks | `bp tasks mine --all -n --json` |
| List the tasks of a project | `bp tasks ls --project store -n --json` (filters: `--assignee me`, `--status`, `--label`, `--sprint current`...) |
| Read a task | `bp tasks show 123 --comments -n --json` |
| Create a task | `bp tasks create "Write the notes" --project store --body '...' -n --json` |
| Change a task | `bp tasks update 123 --status "In progress" --due friday -n --json` |
| Complete a task | `bp tasks done 123 -n --json` |
| Comment on a task | `bp tasks comment 123 --body '...' -n --json` |
| Read the latest messages of a chat | `bp messages ls general -n --json` |
| Post a message | `bp messages send general "The build is ready" -n --json` |
| Use a button under a bot's message | `bp messages act general 42 1 -n --json` (the message, then the number of the button in `payload.actions`, from 1) |
| Open the form of a bot's button | `bp messages act general 42 1 -n --json` (prints the form: `id`, `state`, `submission`, `form` with its inputs and buttons, `time_zone`) |
| Send a form | `bp forms submit <form> <button> --values-file values.json --submission 0 -n --json` (`-` reads stdin; the `submission` last read) |
| Read or cancel a form | `bp forms show <form> -n --json`, `bp forms cancel <form> -n` |
| Read a page as Markdown | `bp docs show "Specs/Roadmap" --raw -n` |
| Create a page | `bp docs create "Roadmap" --folder Specs --body-file roadmap.md -n --json` |
| Replace the text of a page | `bp docs edit "Specs/Roadmap" --body-file roadmap.md -n --json` |
| Search tasks, pages and messages | `bp search checkout -n --json` (`--in tasks,docs` for some of them) |
| See my agenda of the week | `bp calendar -n --json` |

- The text of tasks, comments, messages and pages is Markdown, from `--body`, or `--body-file` (`-` reads stdin). Never use `-e`: it opens an editor.
- A button with `disabled: true` only says what happened: it counts in the numbers, and using it exits 6.
- A button under a bot's message may tell the bot to act at once: use one only when the user asked for it.
- Exit code 6 on a button or a form: read the error. The bot may not answer for now, or was removed from the channel (tell the user, try again later at most once), the form may have moved on (`bp forms show`), or it can no longer be sent (stop).
- A form's values are a JSON object by input id. Exit code 1 with `{"fields": ...}` on stdout means nothing was sent: correct the rules broken by each input. With the state `open`, look at `errors`, `message` and `failure`, then at `form`: it may be another step. With `waiting`, read it again later with `bp forms show`: never send it twice. Exit code 6 means it moved on: read it again.
- A form's button with `people_only` is for the user: ask them to press it themselves, never work around the refusal with `bp api`. One with `confirm` needs `--yes`: ask the user its question first.
- `bp docs edit` and `bp tasks update --body` replace the whole text: read it first, and send it back whole with your change. Exit code 6 means someone changed it meanwhile: read it again.
- Lists stop at 30 items: `--limit` changes that, `--all` reads everything.
- `--jq` filters the JSON of any command: `bp tasks mine --all -n --jq '.[] | {number, name}'`.

## The API (bp api)

For what no command does: `bp api ws <METHOD> <path>` calls a route with the workspace's session; `bp api adm` with an instance administration's.

```sh
bp api routes -n tasks                          # find a route: method, path, who may call it
bp api describe -n POST /projects/{id}/tasks    # its parameters, body fields and answers
bp api ws GET /projects -n --json               # call it
bp api ws POST /projects -f name=Website -f private:=true -n --json
bp api ws GET /projects -n --paginate --jq '.list[] | {id, name}'
```

- `-f key=value` sends a string field, `-f key:=value` any JSON value (number, boolean, null, array, object), dotted keys nest (`-f owner.name=Ana`). `-d '<json>'`, `-d @file.json` or `-d -` (stdin) sends a whole body. `-Q key=value` adds a query parameter.
- `--paginate` reads every page of a list (`{"list": [...]}`); `--jq` filters the answer.
- An error answer is printed too, and the exit code follows its status.
- `-e` opens an editor: never use it.
- Rich text takes Markdown where a field says so (`description_markdown`, `markdown`); `bp api describe` tells.
