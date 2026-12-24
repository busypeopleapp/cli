# bp folders (fd)

Create and arrange the folders of the pages

```sh
bp folders [command [command options]]
```

A folder is named by its id, or by its path from the root: the names of its folders then its own, separated by /, case ignored (Specs/2026); / is the root. bp d ls lists what a folder holds. Without a subcommand in the interactive mode, the folders: Enter goes into one, Backspace up, and n, r, m, d and a create, rename, move, trash a folder or show its access.

## bp folders create (mkdir, new)

Create a folder

```sh
bp folders create [options] <name>
```

Creates the folder in --parent, or at the root. The name may be a path, Specs/2027: its folders must exist, unless --parents creates them. A folder's name is unique among its siblings, whatever its case.

**Flags**

| Flag | Does |
|---|---|
| `--parent <folder>` | the folder to create it in (the root by default) |
| `--parents, -p` | creates the missing folders of the path |

## bp folders rename

Rename a folder

```sh
bp folders rename <folder> <name>
```

## bp folders move (mv)

Move a folder into another, or among its siblings

```sh
bp folders move [options] <folder>
```

--to moves the folder, with what it holds, into another (/ for the root), last of it. --after or --before places it next to a sibling, in the folder of --to or where it is.

**Flags**

| Flag | Does |
|---|---|
| `--to <folder>` | the folder to move it into |
| `--after <folder>` | the folder to place it right after |
| `--before <folder>` | the folder to place it right before |

## bp folders trash (rm)

Move folders to the trash

```sh
bp folders trash <folder...>
```

A folder goes to the trash with its folders and the pages it holds; pages only linked into it stay where they are. bp fd restore brings it back. Without arguments in the interactive mode, the trash opens: r restores, d deletes for good.

## bp folders restore

Take folders out of the trash

```sh
bp folders restore <folder...>
```

A folder is named by its id or its name, as bp d trash ls lists them. It comes back with what went with it, into its folder, or at the root when that folder is gone.

## bp folders path

Print the path of a folder

```sh
bp folders path <folder>
```

Prints the path of the folder from the root (/Specs/2026), for a folder named by its id.

## bp folders access

Read and change who may open a folder

```sh
bp folders access [command [command options]]
```

Each entry gives a level, view, comment, edit or manage, to the workspace's members, a member, a group, or a project's members. A folder also gets the access of its parents, unless it is restricted; its pages get its access in turn. A project's folder stays restricted, its members editing it and its admins managing it.

## bp folders access get

Show who may open a folder, and how

```sh
bp folders access get <folder>
```

## bp folders access set

Change who may open a folder

```sh
bp folders access set [options] <folder>
```

Changes only the entries given, and keeps the others: --member alice@example.com=edit, --group design=comment, --project mobile=view, --workspace view; none takes an access away. --restricted=false gives the folder the access of its parents again.

**Flags**

| Flag | Does |
|---|---|
| `--restricted` | only the folder's own entries count, not its parents' |
| `--workspace <level>` | the level of the workspace's members: view, comment, edit, manage, or none to take it away |
| `--member <member=level>` | a member's access: member=level (repeat it) |
| `--group <group=level>` | a group's access: group=level (repeat it) |
| `--project, -p <project=level>` | the access of a project's members: project=level (repeat it) |

[All the commands and the global flags](README.md)
