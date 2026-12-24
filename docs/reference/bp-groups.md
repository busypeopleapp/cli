# bp groups (g)

List the groups of members, and manage them

```sh
bp groups [command [command options]]
```

A group gives its members access to pages together, and is mentioned at once. It is named by its name or its id. Everything but list, show and members list is for the admins of the workspace. The groups of projects are bp pg; the pages a group reads first are bp d read-first --group.

## bp groups list (ls)

List the groups, by name

```sh
bp groups list [options] [search]
```

The search is looked for in the names. In the interactive mode, a view: Enter shows a group, m opens its members, and for the admins n makes a group, e changes one, d deletes one.

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp groups show

Show a group and its members

```sh
bp groups show <group>
```

## bp groups create (add)

Create a group of members

```sh
bp groups create [options] <name>
```

Two groups can't have the same name, whatever its case.

**Flags**

| Flag | Does |
|---|---|
| `--description <description>` | its description |
| `--member, -m <member>` | a member to add to it; can be repeated |

## bp groups update (edit)

Rename a group, or change its description

```sh
bp groups update [options] <group>
```

Only what is given changes; --description "" clears it. Without a flag in the interactive mode, a form has both.

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | its new name |
| `--description <description>` | its description |

## bp groups remove (rm)

Delete groups

```sh
bp groups remove <group>...
```

Their members stay in the workspace, without the access the group gave them.

## bp groups members

List the members of a group, add and remove some

```sh
bp groups members [command [command options]]
```

## bp groups members list (ls)

List the members of a group, the first added first

```sh
bp groups members list [options] <group>
```

In the interactive mode, a view: for the admins, a adds members and d removes one.

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp groups members add

Add members to a group

```sh
bp groups members add <group> <member>...
```

## bp groups members remove (rm)

Remove members from a group

```sh
bp groups members remove <group> <member>...
```

[All the commands and the global flags](README.md)
