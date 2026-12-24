# bp poll

Create polls in the chats, vote on them and close them

```sh
bp poll [command [command options]]
```

A chat is named as bp chats does: general, ch:general, the number of a topic's task, or its id. A poll is a message of its chat, named by its number there, as bp messages ls shows it, or by its id; its options, by their text or their number.

## bp poll create (new)

Create a poll in a chat

```sh
bp poll create [options] <chat> <question...>
```

A poll has 2 to 20 options, one --option each. In interactive mode, bp poll create alone asks for everything. @ada@example.com and @"Ada Lovelace" mention a member in the question.

**Flags**

| Flag | Does |
|---|---|
| `--option, -o <option>` | an option to choose (repeat it) |
| `--multiple, -m` | lets people choose several options |
| `--anonymous` | hides who voted |
| `--open-options` | lets those who answer add options |
| `--closes <time>` | closes the poll at this time: in 2h, tomorrow 9:00, 2026-12-24 08:00, or at the end of a day such as friday |
| `--thread, -t <message>` | posts it in the thread of this message: its number or id |

## bp poll show (s)

Show a poll: its options, their votes and who gave them

```sh
bp poll show <chat> <poll>
```

✓ marks what I chose. An anonymous poll doesn't say who voted.

## bp poll vote (v)

Vote on a poll, in place of my votes there

```sh
bp poll vote <chat> <poll> [option...]
```

An option is its text, or its number as bp poll show gives it; several only when the poll takes them. Without one, bp asks in interactive mode.

## bp poll retract

Take my votes on a poll back

```sh
bp poll retract <chat> <poll>
```

## bp poll add-option (add)

Add an option to a poll whose author lets people do so

```sh
bp poll add-option <chat> <poll> <text...>
```

The option goes last; adding it doesn't vote for it.

## bp poll close

Close a poll: nobody votes on it any more

```sh
bp poll close <chat> <poll>
```

Yours, or anyone's for an admin of the channel or of the workspace. It can't be opened again.

[All the commands and the global flags](README.md)
