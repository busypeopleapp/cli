# bp project-groups (pg)

Manage the project groups

```sh
bp project-groups [command [command options]]
```

A project group gathers projects: its members are members of its projects, and its task statuses and label categories are theirs too.

## bp project-groups list (ls)

List the project groups

```sh
bp project-groups list [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp project-groups show

Show a project group: its details and projects

```sh
bp project-groups show [options] <group>
```

**Flags**

| Flag | Does |
|---|---|
| `--web, -W` | opens it in the browser rather than showing it |

## bp project-groups create (add)

Create a project group

```sh
bp project-groups create [options] <name>
```

The server makes its slug from the name; bp pg update --slug changes it. Workspace admins create groups.

**Flags**

| Flag | Does |
|---|---|
| `--description <description>` | its description |
| `--icon <name>` | its Lucide icon name, such as folder |
| `--private` | seen only by its members and the workspace admins |

## bp project-groups update (edit)

Change a project group

```sh
bp project-groups update [options] <group>
```

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--slug <slug>` | the new slug: lowercase letters, digits and hyphens |
| `--description <description>` | the new description; empty removes it |
| `--icon <name>` | the new Lucide icon name; empty removes it |
| `--private` | private, or open with --private=false |

## bp project-groups delete (rm)

Delete a project group; its projects stay, out of any group

```sh
bp project-groups delete <group>
```

## bp project-groups members (m)

Manage the members of a project group

```sh
bp project-groups members [command [command options]]
```

The members of a group are members of each of its projects. Its admins manage it: bp pg admins.

## bp project-groups members list (ls)

List the members of a project group

```sh
bp project-groups members list [options] <group>
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--admins` | only the admins of the group |
| `--search, -s <words>` | only the members whose names or email hold these words (3 characters or more) |

## bp project-groups members add

Add members to a project group

```sh
bp project-groups members add <group> <member>...
```

## bp project-groups members rm (remove)

Remove members from a project group; they keep what they have through other groups

```sh
bp project-groups members rm <group> <member>...
```

## bp project-groups admins

Grant or take back the admin role of a project group

```sh
bp project-groups admins [command [command options]]
```

Granting the admin role makes the member a member of the group first if needed; taking it back leaves them a member. bp pg members ls --admins lists them.

## bp project-groups admins add

Make members admins of a project group

```sh
bp project-groups admins add <group> <member>...
```

## bp project-groups admins rm (remove)

Take back the admin role of members of a project group; they stay members

```sh
bp project-groups admins rm <group> <member>...
```

## bp project-groups statuses (st)

Manage the task statuses

```sh
bp project-groups statuses [command [command options]]
```

A task with no status is to do. Each status says which statuses a task may come from: --from-todo for a task with no status, --after for the others.

## bp project-groups statuses list (ls)

List the task statuses

```sh
bp project-groups statuses list <group>
```

## bp project-groups statuses add (create)

Add a task status

```sh
bp project-groups statuses add [options] <group> <name>
```

**Flags**

| Flag | Does |
|---|---|
| `--color <color>` | its color, such as #0a6cb0; empty for none |
| `--from-todo` | a task with no status may move to it |
| `--after <status>` | a status a task may come from, repeatable; replaces the list |

## bp project-groups statuses update (edit)

Change a task status

```sh
bp project-groups statuses update [options] <group> <status>
```

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--color <color>` | its color, such as #0a6cb0; empty for none |
| `--from-todo` | a task with no status may move to it |
| `--after <status>` | a status a task may come from, repeatable; replaces the list |

## bp project-groups statuses rm (remove, delete)

Delete a task status

```sh
bp project-groups statuses rm <group> <status>
```

## bp project-groups labels (lb)

Manage the label categories and their values

```sh
bp project-groups labels [command [command options]]
```

A label is a value of a category, written category::value (priority::high). A category is single-choice unless --multiple. A project uses its group's categories too.

## bp project-groups labels list (ls)

List the label categories and their values

```sh
bp project-groups labels list <group>
```

## bp project-groups labels add (create)

Add a label category

```sh
bp project-groups labels add [options] <group> <name> [value...]
```

**Flags**

| Flag | Does |
|---|---|
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |
| `--multiple` | a task may have several of its values |
| `--priority <priority>` | its priority, from 0 (shown first) to 5 (last) |

## bp project-groups labels update (edit)

Change a label category

```sh
bp project-groups labels update [options] <group> <category>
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

## bp project-groups labels rm (remove, delete)

Delete a label category and its values

```sh
bp project-groups labels rm <group> <category>
```

## bp project-groups labels values (v)

Manage the values of a label category

```sh
bp project-groups labels values [command [command options]]
```

## bp project-groups labels values add (create)

Add a value to a label category

```sh
bp project-groups labels values add [options] <group> <category> <value>
```

**Flags**

| Flag | Does |
|---|---|
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |

## bp project-groups labels values update (edit)

Change or move a value of a label category

```sh
bp project-groups labels values update [options] <group> <category> <value>
```

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--position <position>` | its new position in the category, from 0 |
| `--short <name>` | a short name of 1 to 5 characters, shown where space is short |
| `--color <color>` | its color, such as #0a6cb0 |
| `--description <description>` | its description |

## bp project-groups labels values rm (remove, delete)

Delete a value of a label category

```sh
bp project-groups labels values rm <group> <category> <value>
```

[All the commands and the global flags](README.md)
