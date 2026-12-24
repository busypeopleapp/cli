# open

`bp open` (`bp o`): the web app's page of a task, page, project, project group, chat or event, opened in the browser.

## Usage

```go
commands := []app.CommandFunc{open.Command}
```

```sh
bp open            # the workspace's home
bp o 124           # task #124
bp o store         # a project, else a project group, by slug
bp o general       # a project, else a group, else a channel of that name
bp o pg:general    # the project group (p: a project, ch: a channel)
bp o '#general'    # a channel; quoted, since # starts a comment in shells
bp o bob@example.com
bp o @"Bob Martin"   # a member, as in mentions: email, full name, nickname or id
bp o Specs/roadmap  # a page by its path
bp o 0199e000-0000-7000-8000-000000000010 --no-browser
```

- **References** (`refs.Resolver.Open`):
  - nothing: the workspace's home (`/`);
  - a task number, `#` optional: `/tasks/<number>`, once the task is found;
  - `#name` or `ch:name`: the channel of that name, case ignored (`GET /chats/`, archived ones included): `/chats/<id>`. Shells read an unquoted `#` as the start of a comment, before any completion runs, so it is written `'#general'`, or `ch:general`;
  - `p:slug`, `pg:slug`: the project, the project group;
  - `@` and a member, as in mentions (`refs.Resolver.Member`: an email, an id, a full name or nickname only one member has), or `me` or an email alone: the direct chat with that member (`/chats/with/<user>`), since the web app has no profile page. A first name alone is not a name; a name several members share is a usage error listing their ids;
  - an id: the page (`/docs/<id>/open`, which shows a description in its task or milestone), else the event (`/calendar?event=<id>&event_calendar=<calendar>`), else the chat it is the id of;
  - otherwise a bare name: the project (`/projects/<slug>`), else the project group (`/project-groups/<slug>`), else the channel of that name. When several have it, the first opens and a notice on stderr names the others with their prefix ("store is also a channel (ch:store)").
  - a path, with a `/` (`Specs/roadmap`): the page at that path from the root (`refs.Resolver.Page`, as `bp docs` names pages).
- **Nothing found** exits 4. The link is built on the workspace's web address (`session.Workspace.URL`).
- **Browser:** opened through `app.State.OpenURL` (`BROWSER` picks it), then "Opened <link>" on stderr (`refs.Browse`). With `--no-browser`, or when the browser can't open, the link is printed on stdout, the error on stderr. JSON: `{"kind", "id", "url"}`.
- **Completion** (`refs.CompleteOpen`): the user's open tasks, projects and project groups by slug, and channels by bare name, all without `#`, then each with its prefix (`p:store`, `pg:engineering`, `ch:general`), since the shells filter the values by the word typed themselves and bp never sees it; the members as `@` and their email, their name as description.
- **`--web` (`-W`)** of `bp t show`, `bp p show` and `bp pg show` opens the same pages (`refs.WebFlag`, `refs.Browse`).

## Commands

| Command   | Alias  | Arguments, flags          | Does                    |
|-----------|--------|---------------------------|-------------------------|
| `bp open` | `bp o` | `[<ref>]`, `--no-browser` | Opens it in the browser |

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`refs`](../../refs/README.md).
