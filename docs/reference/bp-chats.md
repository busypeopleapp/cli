# bp chats (ch)

List and manage the chats: channels, groups, topics and direct chats

```sh
bp chats [options] [command [command options]]
```

A chat is named by the name of its channel, group or topic (general, ch:general or '#general'), by @ and a member for your direct chat with them, by the number of a topic's task, or by its id.

**Flags**

| Flag | Does |
|---|---|
| `--unread, -u` | only the chats with something to read |
| `--kind, -k <kind>` | only the chats of this kind: channel, direct, group or topic |
| `--hidden` | the chats I hid too |
| `--archived` | the archived chats too |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp chats list (ls)

List my chats, the latest active first

```sh
bp chats list [options]
```

In interactive mode, a view: Enter or o shows a chat, r marks it read, m mutes or unmutes it, w opens it in the browser.

**Flags**

| Flag | Does |
|---|---|
| `--unread, -u` | only the chats with something to read |
| `--kind, -k <kind>` | only the chats of this kind: channel, direct, group or topic |
| `--hidden` | the chats I hid too |
| `--archived` | the archived chats too |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp chats directory (dir)

List the public channels, those I am not in too

```sh
bp chats directory [options]
```

Sorted by name, the default channel first, or by members, the largest first.

**Flags**

| Flag | Does |
|---|---|
| `--name <text>` | only the channels whose name has this text |
| `--sort <field>` | sorts by this field: name, members |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp chats show

Show a chat: its details, members and pinned messages

```sh
bp chats show [options] <chat>
```

**Flags**

| Flag | Does |
|---|---|
| `--web, -W` | opens it in the browser rather than showing it |

## bp chats create (new)

Create a channel

```sh
bp chats create [options] <name>
```

Workspace admins create channels, and become their admins. Anyone joins a public channel; a closed one is on invitation; a private one too, and its messages are end-to-end encrypted, which can't be changed later.

**Flags**

| Flag | Does |
|---|---|
| `--description <description>` | its description; empty removes it |
| `--visibility, -V <who>` | who joins it: public (anyone), closed (those invited) or private (those invited, end-to-end encrypted) |
| `--members-invite` | its members invite others, or only its admins with --members-invite=false |
| `--member <member>` | a member to add, repeatable |

## bp chats group

Create a group, end-to-end encrypted

```sh
bp chats group [options] <member>...
```

This machine starts its encryption, so it must be one of my devices: see bp e2ee.

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | its name; its members otherwise |

## bp chats dm

Open a direct chat with a member, end-to-end encrypted

```sh
bp chats dm <member>
```

The one there already, if any. This machine starts the encryption of a new one, so it must be one of my devices: see bp e2ee. Then write there with bp messages send ada@example.com, or bp chat ada@example.com.

## bp chats update (edit)

Change a channel, or rename a group

```sh
bp chats update [options] <chat>
```

Only the flags given change. The admins of a channel change it; any member renames a group. Direct chats and topics can't be changed.

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the new name |
| `--archived` | archives it, or takes it back with --archived=false |
| `--description <description>` | its description; empty removes it |
| `--visibility, -V <who>` | who joins it: public (anyone) or closed (those invited) |
| `--members-invite` | its members invite others, or only its admins with --members-invite=false |

## bp chats delete (rm)

Delete a channel or a group, with all its messages and files

```sh
bp chats delete <chat>
```

bp chats update --archived keeps it, read-only.

## bp chats join

Join a public channel

```sh
bp chats join <chat>
```

Workspace admins also join closed channels and groups, by their id, which the admin log records.

## bp chats leave

Leave a channel or a group

```sh
bp chats leave <chat>
```

The last admin of a channel names another one first (bp chats members role). A direct chat is hidden instead: bp chats prefs --hide.

## bp chats members (m)

Manage the members of a chat

```sh
bp chats members [command [command options]]
```

## bp chats members list (ls)

List the members of a chat, its admins first

```sh
bp chats members list [options] <chat>
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp chats members add

Add members to a channel or a group

```sh
bp chats members add <chat> <member>...
```

## bp chats members rm (remove)

Remove members from a channel or a group

```sh
bp chats members rm <chat> <member>...
```

## bp chats members role

Make members of a channel its admins, or members again

```sh
bp chats members role [options] <chat> <member>...
```

**Flags**

| Flag | Does |
|---|---|
| `--role, -r <role>` | their role: admin or member |

## bp chats bans

Manage who is banned from a channel

```sh
bp chats bans [command [command options]]
```

## bp chats bans list (ls)

List who is banned from a channel, the latest first

```sh
bp chats bans list [options] <chat>
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp chats bans add

Remove people from a channel, and keep them from joining it again

```sh
bp chats bans add <chat> <member>...
```

## bp chats bans rm (remove)

Let banned people join a channel again

```sh
bp chats bans rm <chat> <member>...
```

## bp chats prefs

Show or change my notifications of a chat, mute it, hide it

```sh
bp chats prefs [options] <chat>
```

Without flags, shows them. --mute takes on, off, or when it ends: in 2h, tomorrow 9:00, friday.

**Flags**

| Flag | Does |
|---|---|
| `--mute <time>` | mutes it (on), until a time, or no more (off) |
| `--notify <what>` | what notifies me: all, mentions or none |
| `--hide` | hides it from my chats, or shows it with --hide=false |

## bp chats notifications (n)

Show or change the emails about the chat messages I did not read

```sh
bp chats notifications [command [command options]]
```

## bp chats notifications get

Show when these emails are sent

```sh
bp chats notifications get
```

## bp chats notifications set

Choose when these emails are sent

```sh
bp chats notifications set [options]
```

batched sends them a little after the messages, at most hourly and not while I am online; daily sends one digest a day; off sends none.

**Flags**

| Flag | Does |
|---|---|
| `--email <when>` | when: batched, daily or off |

## bp chats read

Mark a chat read, or one of the threads I follow

```sh
bp chats read [options] <chat>
```

**Flags**

| Flag | Does |
|---|---|
| `--thread, -t <message>` | the thread of this message instead: its number or id |

[All the commands and the global flags](README.md)
