# bp messages (msg)

Read, follow, send and search the messages of the chats

```sh
bp messages [command [command options]]
```

A chat is named as bp chats does: general, ch:general, the number of a topic's task, or its id. A message is named by its number in the chat, as bp messages ls shows it, or by its id. The messages of private chats (direct chats, groups, private channels) are end-to-end encrypted: this machine reads them once it is one of my devices, see bp e2ee.

## bp messages list (ls)

List the latest messages of a chat, oldest first

```sh
bp messages list [options] <chat>
```

With --since, every message since then, unless --limit is given. The replies of a thread are listed with --thread. --follow then shows the new messages as they come, the replies of every thread too, those changed or deleted again, and the reactions when read in a terminal, until Ctrl+C; for scripts, use it with --jsonl. Listing marks nothing read: see bp chats read.

**Flags**

| Flag | Does |
|---|---|
| `--since <date>` | only the messages since this date: 2h, 3d, yesterday, 2026-12-01, "2026-12-01 09:30" |
| `--thread, -t <message>` | the thread of this message instead: its number or id |
| `--follow, -f` | keeps on showing the messages as they come |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp messages send (s)

Send a message to a chat, with files

```sh
bp messages send [options] <chat> [text...]
```

The text is Markdown: the arguments after the chat, data piped to it (make test | bp messages send general), --body, --body-file or the editor, which opens without them in interactive mode. @ada@example.com and @"Ada Lovelace" mention a member, @channel everyone in the chat, @here those online. --thread replies in the thread of a message, --reply-to quotes one.

**Flags**

| Flag | Does |
|---|---|
| `--attach, -a <file>` | attaches this file (repeat it); - is stdin |
| `--thread, -t <message>` | replies in the thread of this message: its number or id |
| `--reply-to, -r <message>` | quotes this message: its number or id |
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp messages edit (e)

Change a message of yours

```sh
bp messages edit [options] <chat> <message> [text...]
```

The new text comes from the arguments, data piped to it, --body, --body-file or the editor, opened on the message; without them, the editor opens in interactive mode.

**Flags**

| Flag | Does |
|---|---|
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp messages delete (rm)

Delete a message

```sh
bp messages delete <chat> <message>
```

Yours, or anyone's for an admin of the channel or of the workspace.

## bp messages history (h)

Show the previous texts of a message

```sh
bp messages history <chat> <message>
```

Of a message of yours, or anyone's for an admin of the channel or of the workspace.

## bp messages act

Use a button under the message of a bot

```sh
bp messages act [options] <chat> <message> <button>
```

A button is named by its number, as bp messages ls shows it with where it leads. One that tells the bot something does so at once. The others lead to a page of BusyPeople or a site. In interactive mode, bp asks where to open what it can show itself: o in bp, w on the web; the rest opens in the browser, as everything does with --web. Otherwise the link is printed.

One that opens a form of the bot asks its questions on a terminal, then waits for the bot. Leaving keeps the form open, and the same button opens it again. In the plain and JSON modes, the form is printed: bp forms submit sends it.

**Flags**

| Flag | Does |
|---|---|
| `--web, -W` | opens it in the browser rather than showing it |
| `--no-browser` | Print the link rather than opening it |
| `--wait <duration>` | waits for the bot to answer a form, for at most this duration; 0 doesn't wait (default: 1m10s) |

## bp messages react

React to a message with an emoji: one emoji, or :shortcode: of a custom one

```sh
bp messages react <chat> <message> <emoji>
```

## bp messages unreact

Take a reaction of yours back from a message

```sh
bp messages unreact <chat> <message> <emoji>
```

## bp messages pin

Pin a message in its chat, for everyone

```sh
bp messages pin <chat> <message>
```

## bp messages unpin

Unpin a message

```sh
bp messages unpin <chat> <message>
```

## bp messages pins

List the pinned messages of a chat, the latest pinned first

```sh
bp messages pins <chat>
```

## bp messages search (find)

Search the messages of the chats, the latest first

```sh
bp messages search [options] <words...>
```

Finds the messages holding words that start with each word given, case and accents ignored, in the public channels, and the closed channels and topics I am in. Private chats are never searched.

**Flags**

| Flag | Does |
|---|---|
| `--chat, -c <chat>` | only in this chat |
| `--from <member>` | only the messages of this member: me, an email or a name |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

[All the commands and the global flags](README.md)
