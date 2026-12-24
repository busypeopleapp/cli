# bp projects (p)

Manage the projects

```sh
bp projects [command [command options]]
```

A project is named by its slug or id. Commands about one project's tasks, milestones or boards take --project, or the default-project preference.

## bp projects list (ls)

List the projects

```sh
bp projects list [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--mine, -m` | only my projects: favorites first, then the most recently active |
| `--favorites, -f` | only my favorite projects |
| `--group, -g <group>` | only the projects of this group, or none for those in no group |
| `--archived <value>` | archived projects: hide (the default), show or only (default: "hide") |
| `--search, -s <words>` | only the projects whose name holds these words |

## bp projects show

Show a project: its details, members and sprints

```sh
bp projects show [options] <project>
```

**Flags**

| Flag | Does |
|---|---|
| `--web, -W` | opens it in the browser rather than showing it |

## bp projects create (add)

Create a project

```sh
bp projects create [options] <name>
```

The server makes its slug from the name; bp p update --slug changes it. Outside a group, workspace admins create projects; in a group, its admins too. --sprints needs the three sprint settings.

**Flags**

| Flag | Does |
|---|---|
| `--group, -g <group>` | the project group to create it in: its members, admins and labels become the project's |
| `--admin <member>` | a member to make an admin, repeatable |
| `--member <member>` | a member to add, repeatable |
| `--description <description>` | its description; empty removes it |
| `--icon <name>` | its Lucide icon name, such as folder; empty removes it |
| `--private` | seen only by its members, or open with --private=false |
| `--milestones` | milestones on, or off with --milestones=false |
| `--sprints` | sprints on, or off with --sprints=false |
| `--sprint-start-day <day>` | the day of the week sprints start on, such as monday |
| `--sprint-length <days>` | the length of a sprint, in days (1 to 365) |
| `--sprint-begin <YYYY-MM-DD>` | the first day of sprint 1 (YYYY-MM-DD), on the start day |

## bp projects update (edit)

Change a project

```sh
bp projects update [options] <project>
```

Only the flags given change. Turning milestones or sprints off hides them without deleting anything; a new sprint length or first day moves the dates of every sprint. bp p move changes its group.

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--slug <slug>` | the new slug: lowercase letters, digits and hyphens |
| `--description <description>` | its description; empty removes it |
| `--icon <name>` | its Lucide icon name, such as folder; empty removes it |
| `--private` | seen only by its members, or open with --private=false |
| `--milestones` | milestones on, or off with --milestones=false |
| `--sprints` | sprints on, or off with --sprints=false |
| `--sprint-start-day <day>` | the day of the week sprints start on, such as monday |
| `--sprint-length <days>` | the length of a sprint, in days (1 to 365) |
| `--sprint-begin <YYYY-MM-DD>` | the first day of sprint 1 (YYYY-MM-DD), on the start day |

## bp projects delete (rm)

Delete a project, its tasks, milestones and boards; workspace admins only

```sh
bp projects delete <project>
```

## bp projects archive

Archive a project: it becomes read-only and leaves the lists

```sh
bp projects archive <project>
```

## bp projects unarchive

Bring an archived project back

```sh
bp projects unarchive <project>
```

## bp projects favorite (fav)

Add a project to my favorites

```sh
bp projects favorite <project>
```

## bp projects unfavorite (unfav)

Remove a project from my favorites

```sh
bp projects unfavorite <project>
```

## bp projects move (mv)

Move a project to a group, or out of its group with none

```sh
bp projects move [options] <project> <group|none>
```

bp checks the move first and says what it changes: who joins or leaves the project, the label categories matched or copied, the task statuses copied or replaced. It asks before anyone or anything is lost (--yes in plain and JSON modes); --dry-run only says. Label conflicts stop the move (exit 6).

**Flags**

| Flag | Does |
|---|---|
| `--dry-run` | only say what it would change |

## bp projects members (m)

Manage the members of a project

```sh
bp projects members [command [command options]]
```

A project's members are its own and those of its group. Removing a member, or the admin role, is refused while only the group gives it: change the group's (bp pg members).

## bp projects members list (ls)

List the members of a project

```sh
bp projects members list [options] <project>
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--admins` | only the admins of the project |
| `--source <value>` | only the project's own members (project), or its group's (group) |
| `--search, -s <words>` | only the members whose names or email hold these words (3 characters or more) |

## bp projects members add

Add members to a project

```sh
bp projects members add <project> <member>...
```

## bp projects members rm (remove)

Remove members from a project; those its group gives stay

```sh
bp projects members rm <project> <member>...
```

## bp projects admins

Grant or take back the admin role of a project

```sh
bp projects admins [command [command options]]
```

Granting the admin role makes the member a member of the project first if needed; taking it back leaves them a member. bp p members ls --admins lists them.

## bp projects admins add

Make members admins of a project

```sh
bp projects admins add <project> <member>...
```

## bp projects admins rm (remove)

Take back the admin role of members of a project; they stay members

```sh
bp projects admins rm <project> <member>...
```

## bp projects activity (act)

Show what happened in a project, newest first

```sh
bp projects activity [options] <project>
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--since <time>` | only what happened since this time: 7d, yesterday, 2026-12-01... |
| `--subject <kind>` | only what is about this kind of thing: task, milestone, member... |

## bp projects boards (b)

Manage the boards of a project, and show them as a kanban

```sh
bp projects boards [command [command options]]
```

A board is a kanban of the project's tasks: Todo (tasks without a status), its status columns, then Completed, with filters on assignees, milestones, sprints and labels. Boards are mine, or shared with every member by an admin. A board is named by its slug, name or id.

## bp projects boards list (ls)

List my boards and the shared boards of a project

```sh
bp projects boards list <project>
```

## bp projects boards show

Show a board as a kanban: move cards with keys

```sh
bp projects boards show [options] <project> [board]
```

Without a board, shows every open task of the project, Todo then every status then Completed. In interactive mode, the arrows select a card, Shift with them (or H, J, K, L) moves it to the next column or up and down its own, 1 to 9 move it to that column, Enter shows it, m shows more, r reloads. Otherwise, lists the cards column by column, --limit of each.

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp projects boards create (add)

Create a board

```sh
bp projects boards create [options] <project> <name>
```

Without --status, the board has a column for every status. --shared shows it to every member of the project: project admins only.

**Flags**

| Flag | Does |
|---|---|
| `--shared` | shows it to every member of the project |
| `--status <status>` | a status column, repeatable, in order; every status without |
| `--todo` | shows the Todo column first (--todo=false hides it) |
| `--completed` | shows the Completed column last |
| `--archived` | shows archived tasks too |
| `--assignee <member>` | only the tasks of this member, repeatable |
| `--milestone <milestone>` | only the tasks of this milestone, repeatable |
| `--sprint <sprint>` | only the tasks of this sprint: a number, repeatable, or current |
| `--labels <filter>` | only the tasks matching this label filter: priority::high and not area::api |

## bp projects boards update (edit)

Change a board

```sh
bp projects boards update [options] <project> <board>
```

Only the flags given change; a list flag replaces the list, none empties it (every status for --status). The owner of the board changes it, and project admins.

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | its new name |
| `--slug <slug>` | its new slug, unique in the project |
| `--shared` | shows it to every member of the project |
| `--status <status>` | a status column, repeatable, in order; every status without |
| `--todo` | shows the Todo column first (--todo=false hides it) |
| `--completed` | shows the Completed column last |
| `--archived` | shows archived tasks too |
| `--assignee <member>` | only the tasks of this member, repeatable |
| `--milestone <milestone>` | only the tasks of this milestone, repeatable |
| `--sprint <sprint>` | only the tasks of this sprint: a number, repeatable, or current |
| `--labels <filter>` | only the tasks matching this label filter: priority::high and not area::api |

## bp projects boards delete (rm)

Delete a board; its tasks stay

```sh
bp projects boards delete <project> <board>
```

## bp projects statuses (st)

Manage the task statuses

```sh
bp projects statuses [command [command options]]
```

A task with no status is to do. Each status says which statuses a task may come from: --from-todo for a task with no status, --after for the others.

## bp projects statuses list (ls)

List the task statuses

```sh
bp projects statuses list <project>
```

## bp projects statuses add (create)

Add a task status

```sh
bp projects statuses add [options] <project> <name>
```

**Flags**

| Flag | Does |
|---|---|
| `--color <color>` | its color, such as #0a6cb0; empty for none |
| `--from-todo` | a task with no status may move to it |
| `--after <status>` | a status a task may come from, repeatable; replaces the list |

## bp projects statuses update (edit)

Change a task status

```sh
bp projects statuses update [options] <project> <status>
```

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--color <color>` | its color, such as #0a6cb0; empty for none |
| `--from-todo` | a task with no status may move to it |
| `--after <status>` | a status a task may come from, repeatable; replaces the list |

## bp projects statuses rm (remove, delete)

Delete a task status

```sh
bp projects statuses rm <project> <status>
```

## bp projects statuses inherit

Use the group's task statuses (on), or a copy of them as the project's own (off)

```sh
bp projects statuses inherit [options] <project> <on|off>
```

On, the project's own statuses go and its tasks in one go back to to do: bp says which first and asks (--yes in plain and JSON modes). Off, the project keeps a copy of the group's statuses; no task changes. --dry-run only says.

**Flags**

| Flag | Does |
|---|---|
| `--dry-run` | only say what it would change |

## bp projects labels (lb)

Manage the label categories and their values

```sh
bp projects labels [command [command options]]
```

A label is a value of a category, written category::value (priority::high). A category is single-choice unless --multiple. A project uses its group's categories too.

## bp projects labels list (ls)

List the label categories and their values

```sh
bp projects labels list <project>
```

## bp projects labels add (create)

Add a label category

```sh
bp projects labels add [options] <project> <name> [value...]
```

**Flags**

| Flag | Does |
|---|---|
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |
| `--multiple` | a task may have several of its values |
| `--priority <priority>` | its priority, from 0 (shown first) to 5 (last) |

## bp projects labels update (edit)

Change a label category

```sh
bp projects labels update [options] <project> <category>
```

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |
| `--multiple` | a task may have several of its values |
| `--priority <priority>` | its priority, from 0 (shown first) to 5 (last) |

## bp projects labels rm (remove, delete)

Delete a label category and its values

```sh
bp projects labels rm <project> <category>
```

## bp projects labels values (v)

Manage the values of a label category

```sh
bp projects labels values [command [command options]]
```

## bp projects labels values add (create)

Add a value to a label category

```sh
bp projects labels values add [options] <project> <category> <value>
```

**Flags**

| Flag | Does |
|---|---|
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |

## bp projects labels values update (edit)

Change or move a value of a label category

```sh
bp projects labels values update [options] <project> <category> <value>
```

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--position <position>` | its new position in the category, from 0 |
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |

## bp projects labels values rm (remove, delete)

Delete a value of a label category

```sh
bp projects labels values rm <project> <category> <value>
```

## bp projects read-first (rf)

Manage the pages to read first in a project

```sh
bp projects read-first [command [command options]]
```

Pages to read first are pinned on the project's home, in order. pin takes page ids; unpin and order take pinned pages by name or id.

## bp projects read-first list (ls)

List the pages to read first, in order

```sh
bp projects read-first list <project>
```

## bp projects read-first pin

Pin pages to read first, after the others

```sh
bp projects read-first pin <project> <page id>...
```

## bp projects read-first unpin

Unpin pages to read first

```sh
bp projects read-first unpin <project> <page>...
```

## bp projects read-first order

Put pinned pages first, in this order; the others follow

```sh
bp projects read-first order <project> <page>...
```

## bp projects calendar (cal)

Show a project's calendar: due dates of tasks and milestones, and sprints

```sh
bp projects calendar [options] <project>
```

**Flags**

| Flag | Does |
|---|---|
| `--from <day>` | from this day: today (the default), 2026-12-01, -7d... |
| `--to <day>` | up to this day, excluded: 30 days after --from by default, 366 at most |

## bp projects feed

Manage the iCal feed of a project's calendar

```sh
bp projects feed [command [command options]]
```

A calendar app subscribes to the feed's secret URL, given only when the feed is made: create makes a new one and ends the previous URL; revoke ends it.

## bp projects feed show

Say whether the project has a feed, and when an app last read it

```sh
bp projects feed show <project>
```

## bp projects feed create

Make a feed and print its secret URL, which ends the previous one

```sh
bp projects feed create <project>
```

## bp projects feed revoke

End the feed: apps subscribed to it stop getting the calendar

```sh
bp projects feed revoke <project>
```

[All the commands and the global flags](README.md)
