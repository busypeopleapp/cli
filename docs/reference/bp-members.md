# bp members (mb)

List the members of the workspace, invite, change and remove them

```sh
bp members [command [command options]]
```

A member is named by their email, their name when nobody else has it, their id, or me. Everything but list and show is for the admins of the workspace. My own profile is bp me.

## bp members list (ls)

List the members, by name

```sh
bp members list [options] [search]
```

The words of the search, of 3 characters or more, are looked for in the names and emails. In the interactive mode, a view: Enter shows a member, and for the admins e changes them, a makes them an admin or takes it back, i sends their invitation again, x signs them out, d removes them.

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--role <role>` | only those of this role: admin or member |
| `--status <status>` | only those of this status: active, invited (no password yet) or disabled (by the instance) |
| `--group, -g <group>` | only those of this group |
| `--bots` | the bots of the integrations, instead of people |
| `--sort <name>` | sorts by name, joined (the latest first) or role (the admins first) |

## bp members show

Show a member

```sh
bp members show <member>
```

## bp members invite (add)

Invite people to the workspace

```sh
bp members invite [options] <email>...
```

Each with their name, as in a mail: "Ada Lovelace \<ada@example.com>"; for one person, --first-name and --last-name give it too. A mail invites them to choose a password, or tells those who have an account that they were added. When the instance sends no mail, bp shows the link to give them. A member removed comes back with their projects and chats.

**Flags**

| Flag | Does |
|---|---|
| `--first-name <name>` | their first name |
| `--last-name <name>` | their last name |
| `--position <position>` | their position, such as Designer |
| `--role <role>` | their role: member (by default) or admin |
| `--group, -g <group>` | adds them to this group; repeatable |
| `--project, -p <project>` | adds them to this project; repeatable |
| `--locale <language>` | the language of a new account, such as fr_FR; the workspace's by default |

## bp members update (edit)

Change the names and the position of a member

```sh
bp members update [options] <member>
```

Only what is given changes; an empty value clears it, but for the first and last names: --position "". Without a flag in the interactive mode, a form has them all.

**Flags**

| Flag | Does |
|---|---|
| `--first-name <name>` | their first name |
| `--last-name <name>` | their last name |
| `--middle-name <name>` | their middle name |
| `--nickname <nickname>` | their nickname |
| `--title <title>` | their title, such as Dr |
| `--position <position>` | their position, such as Designer |

## bp members remove (rm)

Remove members from the workspace

```sh
bp members remove <member>...
```

They lose access; their account, their other workspaces and what they wrote stay, and inviting them again gives them back their projects and chats. An admin has their role taken back first: bp mb admin revoke.

## bp members admin

Make members admins of the workspace, or take it back

```sh
bp members admin [command [command options]]
```

The admins manage the workspace: its settings, its members, its integrations. bp mb ls --role admin lists them.

## bp members admin grant

Make members admins of the workspace

```sh
bp members admin grant <member>...
```

## bp members admin revoke

Take back the admin role of members; not my own

```sh
bp members admin revoke <member>...
```

## bp members resend

Send again the invitation of members who never chose a password

```sh
bp members resend <member>...
```

At most once an hour; the links sent before still work. When the instance sends no mail, bp shows the link to give them.

## bp members sign-out

End the sessions of members in the workspace

```sh
bp members sign-out <member>...
```

On all their devices, which are told why; a mail tells them too. They can sign in again. My own current session stays.

## bp members picture (pic)

Set or remove the picture of a member

```sh
bp members picture [command [command options]]
```

## bp members picture set

Set the picture of a member

```sh
bp members picture set <member> <file>
```

A square JPEG, PNG, WebP or GIF, of 128 to 2048 pixels a side, up to 5 MB; - reads it from stdin.

## bp members picture remove (rm)

Remove the picture of members

```sh
bp members picture remove <member>...
```

They are notified.

[All the commands and the global flags](README.md)
