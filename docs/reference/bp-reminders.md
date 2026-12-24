# bp reminders (rem)

My reminders, and those I set for others

```sh
bp reminders [options] [command [command options]]
```

Dates of the pages I see asking to be reminded, first dates of my to-dos, reminders set from chats (/remindme, or by others for me) and those set alone. In interactive mode, a view of the overdue and upcoming ones (or the --state given): f picks the states, d marks done or not, o turns off or back on, Enter opens the page.

**Flags**

| Flag | Does |
|---|---|
| `--state <states>` | only the reminders in these states: overdue, upcoming, done, sent or disabled (repeated, or comma-separated) |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp reminders list (ls)

List my reminders, by when they are due

```sh
bp reminders list [options]
```

Dates of the pages I see asking to be reminded, first dates of my to-dos, reminders set from chats (/remindme, or by others for me) and those set alone. In interactive mode, a view of the overdue and upcoming ones (or the --state given): f picks the states, d marks done or not, o turns off or back on, Enter opens the page.

**Flags**

| Flag | Does |
|---|---|
| `--state <states>` | only the reminders in these states: overdue, upcoming, done, sent or disabled (repeated, or comma-separated) |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp reminders count

Count my reminders

```sh
bp reminders count [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--state <states>` | only the reminders in these states: overdue, upcoming, done, sent or disabled (repeated, or comma-separated) |

## bp reminders add (set)

Set a reminder, for me or for another member

```sh
bp reminders add [options] <when> [note...]
```

when is in 2h, tomorrow 9:00, friday, 17:30 or 2026-12-24 08:00; a day without a time reminds at 9:00. Without --chat, the reminder stands alone and needs a note.

**Flags**

| Flag | Does |
|---|---|
| `--for <member>` | the member to remind, me without it |
| `--chat <chat>` | the chat it is set from, which the member reminded reads |
| `--message <message>` | the message of the chat it is about: its number or id |
| `--tz <zone>` | the time zone of when (IANA, Europe/Paris), the local one without it |

## bp reminders done

Mark a reminder done, so that it is not sent

```sh
bp reminders done [options] <reminder id>
```

A to-do's reminder is done with its to-do: check the to-do in its page, or complete its task.

**Flags**

| Flag | Does |
|---|---|
| `--undo` | marks it not done |

## bp reminders off

Turn a reminder off before it is sent

```sh
bp reminders off [options] <reminder id>
```

**Flags**

| Flag | Does |
|---|---|
| `--undo` | turns it back on |

## bp reminders others

List the reminders I set for others, by when they are due

```sh
bp reminders others [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp reminders cancel

Cancel a reminder I set for someone, before it is sent

```sh
bp reminders cancel <reminder id>
```

[All the commands and the global flags](README.md)
