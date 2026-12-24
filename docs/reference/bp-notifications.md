# bp notifications (n, inbox)

My inbox: what happened that concerns me

```sh
bp notifications [command [command options]]
```

## bp notifications list (ls)

List my notifications, newest first

```sh
bp notifications list [options]
```

In interactive mode, Enter opens what a notification is about (a page, a task) and marks it read, q goes back to the list, and c copies the bp command that shows it.

**Flags**

| Flag | Does |
|---|---|
| `--unread, -u` | only the unread ones |
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp notifications watch (w)

Print my new notifications as they come

```sh
bp notifications watch
```

Until Ctrl+C, the oldest first; those already there are left to bp n ls. Watching marks nothing read. For scripts, use it with --jsonl.

## bp notifications count

Count my unread notifications

```sh
bp notifications count
```

## bp notifications read

Mark notifications read

```sh
bp notifications read [options] [notification id...]
```

Marks the notifications given read, by their id as bp n ls --json shows it, or all of them with --all.

**Flags**

| Flag | Does |
|---|---|
| `--all` | marks every notification read |

## bp notifications email

The email digest of my unread notifications

```sh
bp notifications email [command [command options]]
```

daily sends one email a day at a time of yours (08:00 by default); batched sends up to a number of emails a day (4 by default), none while you are online; off sends none.

## bp notifications email get (show)

Show how my unread notifications are emailed

```sh
bp notifications email get
```

## bp notifications email set

Change how my unread notifications are emailed

```sh
bp notifications email set [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--digest <mode>` | the digest's mode: daily, batched or off |
| `--at <HH:MM>` | when the daily email goes, as HH:MM in my time zone |
| `--per-day <day>` | the most batched emails a day, 1 to 24 |

[All the commands and the global flags](README.md)
