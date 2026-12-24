# bp tasks (t)

Manage the tasks of the projects

```sh
bp tasks [command [command options]]
```

A task is named by its number in the workspace, # optional: #124 or 124. Commands about a project's tasks take --project, else the default-project preference.

## bp tasks list (ls)

List the tasks of a project

```sh
bp tasks list [options]
```

Open tasks, newest first, unless --completed or --archived. The filters add up: a task matches each of them, and one of the values of a repeated flag (but every --label).

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |
| `--assignee, -a <member>` | tasks assigned to this member (repeat it): me, an email, a name or an id; none for nobody, alone or with others |
| `--status, -s <status>` | tasks with this status (repeat it): a name or an id; todo for none, alone or with others |
| `--milestone, -m <milestone>` | tasks of this milestone (repeat it): a name or an id; none for none, alone or with others |
| `--sprint <sprint>` | tasks planned in this sprint (repeat it): a number or current; none for none, alone or with others |
| `--label, -l <label>` | tasks with this label (repeat it: every one): category::value, a value or an id |
| `--labels <filter>` | a label filter: priority::high and not area::[api, web], category::* for any value |
| `--due-before <day>` | tasks due on or before this day |
| `--due-after <day>` | tasks due on or after this day |
| `--parent <task>` | the sub-tasks of this task |
| `--top-level` | leaves the sub-tasks out |
| `--completed, -c` | shows the done tasks too: completed and closed |
| `--archived` | shows the archived tasks too |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--sort <field>` | sorts by this field: created, name, assignee, due_date, done_at, position |
| `--desc` | sorts in descending order |

## bp tasks mine

List my open tasks, across projects

```sh
bp tasks mine [options]
```

Overdue first, then by due date; then the tasks without one, those of their project's current sprint first.

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | only the tasks of this project: its slug or id |
| `--due-before <day>` | tasks due on or before this day |
| `--current-sprint` | only the tasks of their project's current sprint |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp tasks search

Search the tasks of every project

```sh
bp tasks search [options] <words...>
```

Finds the tasks whose name and description hold words starting with each word given, case and accents ignored; a number finds that task. Open tasks come first, then the done and archived ones.

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | only the tasks of this project: its slug or id |
| `--open` | only the open tasks: neither done nor archived |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp tasks show (view)

Show a task: its fields, description, sub-tasks and pages

```sh
bp tasks show [options] <task>
```

**Flags**

| Flag | Does |
|---|---|
| `--comments, -c` | adds the comment threads |
| `--web, -W` | opens it in the browser rather than showing it |

## bp tasks create (new)

Create a task

```sh
bp tasks create [options] [name...]
```

Creates the task in --project (else the default-project preference), or under --parent. Its description comes from --body, --body-file or the editor (-e), in Markdown. Without a name, a form asks for it in interactive mode, with its description, status and assignee.

**Flags**

| Flag | Does |
|---|---|
| `--project <project>` | the project: its slug or id; the default-project preference otherwise |
| `--assignee, -a <member>` | the member it is assigned to: me, an email, a name or an id; none for nobody |
| `--status, -s <status>` | its status: a name or an id; todo for none |
| `--milestone, -m <milestone>` | its milestone: a name or an id; none for none |
| `--sprint <sprint>` | the sprint it is planned in: a number or current; none for none |
| `--label, -l <label>` | a label: category::value, a value or an id (repeat it); none for none |
| `--due <day>` | its due day: 2026-12-31, tomorrow, friday, +2w...; none removes it |
| `--parent, -p <task>` | makes it a sub-task of this task, in its project |
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp tasks update (edit)

Change a task's fields or description

```sh
bp tasks update [options] <task>
```

Only the flags given change. --label replaces every label, --add-label and --rm-label change some. --body, --body-file or the editor (-e, on the current description) write a new version of the description. bp t move changes its parent or place.

**Flags**

| Flag | Does |
|---|---|
| `--name, -N <name>` | its new name |
| `--assignee, -a <member>` | the member it is assigned to: me, an email, a name or an id; none for nobody |
| `--status, -s <status>` | its status: a name or an id; todo for none |
| `--milestone, -m <milestone>` | its milestone: a name or an id; none for none |
| `--sprint <sprint>` | the sprint it is planned in: a number or current; none for none |
| `--label, -l <label>` | a label: category::value, a value or an id (repeat it); none for none |
| `--due <day>` | its due day: 2026-12-31, tomorrow, friday, +2w...; none removes it |
| `--add-label <label>` | adds this label (repeat it) |
| `--rm-label <label>` | removes this label (repeat it) |
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp tasks batch

Change the assignee, due day, milestone or sprint of many tasks at once

```sh
bp tasks batch [options] <task...>
```

Every task gets the values given, in one change per project. bp t update changes the other fields, one task at a time; bp t done, close and archive take many tasks too.

**Flags**

| Flag | Does |
|---|---|
| `--assignee, -a <member>` | the member it is assigned to: me, an email, a name or an id; none for nobody |
| `--due <day>` | its due day: 2026-12-31, tomorrow, friday, +2w...; none removes it |
| `--milestone, -m <milestone>` | its milestone: a name or an id; none for none |
| `--sprint <sprint>` | the sprint it is planned in: a number or current; none for none |

## bp tasks done (complete)

Mark tasks completed

```sh
bp tasks done [options] <task...>
```

**Flags**

| Flag | Does |
|---|---|
| `--with-sub-tasks` | does the same to their open sub-tasks |

## bp tasks undone

Mark completed tasks not completed

```sh
bp tasks undone <task...>
```

## bp tasks close

Close tasks: done without being completed

```sh
bp tasks close [options] <task...>
```

**Flags**

| Flag | Does |
|---|---|
| `--with-sub-tasks` | does the same to their open sub-tasks |

## bp tasks reopen

Reopen closed tasks, in their status

```sh
bp tasks reopen <task...>
```

## bp tasks archive

Archive tasks: they leave the lists

```sh
bp tasks archive <task...>
```

## bp tasks unarchive

Bring archived tasks back

```sh
bp tasks unarchive <task...>
```

## bp tasks move (mv)

Move a task: in its column's order, to another status, or under another task

```sh
bp tasks move [options] <task>
```

--after and --before place it next to a task, in that task's column or among its siblings; without them, it goes on top. A task moved under a parent leaves its milestone and sprint.

**Flags**

| Flag | Does |
|---|---|
| `--after <task>` | puts it right after this task |
| `--before <task>` | puts it right before this task |
| `--status, -s <status>` | moves it to this status: a name or an id; todo for none |
| `--parent, -p <task>` | makes it a sub-task of this task; none makes it a task of its own |

## bp tasks delete (rm)

Delete a task, with its sub-tasks

```sh
bp tasks delete <task>
```

## bp tasks comments (c)

Read and change the comments of a task

```sh
bp tasks comments [command [command options]]
```

A comment is named by its place, as bp t comments ls shows it (1.2: the second comment of the first thread), or by its id. bp t comment writes one.

## bp tasks comments list (ls)

List the comment threads of a task, oldest first

```sh
bp tasks comments list <task>
```

## bp tasks comments edit

Change a comment of yours

```sh
bp tasks comments edit [options] <task> <comment>
```

The new text comes from --body, --body-file or the editor, opened on the comment; without them, the editor opens in interactive mode.

**Flags**

| Flag | Does |
|---|---|
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp tasks comments delete (rm)

Delete a comment

```sh
bp tasks comments delete <task> <comment>
```

## bp tasks comments react

React to a comment with an emoji: one emoji, or :shortcode: of a custom one

```sh
bp tasks comments react <task> <comment> <emoji>
```

## bp tasks comments unreact

Take a reaction of yours back

```sh
bp tasks comments unreact <task> <comment> <emoji>
```

## bp tasks comment (cm)

Comment on a task, or reply in a thread

```sh
bp tasks comment [options] <task>
```

The comment is Markdown, without headings or tables, from --body, --body-file or the editor; without them, the editor opens in interactive mode. --reply-to answers in the thread of a comment.

**Flags**

| Flag | Does |
|---|---|
| `--reply-to, -r <comment>` | replies in the thread of this comment: its place (1, 1.2) or id |
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp tasks pages

List, link and unlink the pages of a task

```sh
bp tasks pages [command [command options]]
```

A page is named by its id or its path (Specs/roadmap), as bp d ls shows them.

## bp tasks pages list (ls)

List the pages linked to a task

```sh
bp tasks pages list <task>
```

## bp tasks pages link

Link pages to a task

```sh
bp tasks pages link <task> <page>...
```

## bp tasks pages unlink

Unlink pages from a task

```sh
bp tasks pages unlink <task> <page>...
```

[All the commands and the global flags](README.md)
