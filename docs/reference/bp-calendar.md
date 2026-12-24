# bp calendar (cal)

My agenda, and the calendars

```sh
bp calendar [options] [command [command options]]
```

Without a subcommand, the events of my calendars this week, but of those I hide: full screen in the interactive mode, where d, w and m show a day, a week or a month, n and p the next and previous one, t today, and Enter an event. A calendar is named by its name, its id, or default for my default one.

**Flags**

| Flag | Does |
|---|---|
| `--day` | shows a day |
| `--week` | shows a week, from Monday (the default) |
| `--month` | shows a month |
| `--date <day>` | the one of this day: today (the default), tomorrow, friday, 2026-12-24, +2w... |

## bp calendar list (ls)

List my calendars and those I subscribed to, or the ones to subscribe to

```sh
bp calendar list [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--shared` | lists every shared calendar of the workspace |
| `--member <member>` | lists the calendars of this member |

## bp calendar show

Show a calendar, my default one without a name

```sh
bp calendar show [calendar]
```

## bp calendar create (new)

Create a calendar of mine, or a shared one

```sh
bp calendar create [options] <name>
```

A calendar of mine is private unless --visibility says otherwise; 10 at most, the default one included. --shared creates one of the workspace, public by default, such as a meeting room's: workspace admins only.

**Flags**

| Flag | Does |
|---|---|
| `--shared` | creates a shared calendar of the workspace |
| `--description <description>` | its description, up to 1000 characters |
| `--color <color>` | its color, such as #0a6cb0 |
| `--visibility <who>` | who reads its events: public (every member) or private (others see when it is busy) |
| `--members-can-edit` | shared: lets every member change its events (=false: no longer) |
| `--no-overlap` | shared: refuses busy events that overlap (=false: no longer) |

## bp calendar update (edit)

Change a calendar, for everyone

```sh
bp calendar update [options] <calendar>
```

Only the flags given change; an empty text clears it. For my calendars, and the shared ones for the workspace admins. bp calendar display --color changes a color for me only.

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | its new name |
| `--description <description>` | its description, up to 1000 characters |
| `--color <color>` | its color, such as #0a6cb0 |
| `--visibility <who>` | who reads its events: public (every member) or private (others see when it is busy) |
| `--members-can-edit` | shared: lets every member change its events (=false: no longer) |
| `--no-overlap` | shared: refuses busy events that overlap (=false: no longer) |

## bp calendar delete (rm)

Delete a calendar, with its events

```sh
bp calendar delete <calendar>
```

My default calendar can't be deleted. Asks first (--yes in scripts).

## bp calendar display

Show a calendar in my views, in a color of mine if I want

```sh
bp calendar display [options] <calendar>
```

One that is not in my list is added to it.

**Flags**

| Flag | Does |
|---|---|
| `--color <color>` | shows it in this color for me only, such as #0a6cb0; empty: the calendar's |

## bp calendar hide

Hide a calendar from my views; it stays in my list

```sh
bp calendar hide <calendar>
```

## bp calendar subscribe

Add a shared calendar, or another member's, to my list

```sh
bp calendar subscribe <calendar>
```

A shared calendar by its name; another member's by its id, which bp calendar ls --member gives.

## bp calendar unsubscribe

Take a calendar out of my list

```sh
bp calendar unsubscribe <calendar>
```

Its color of mine goes too. My own calendars stay, as the shared ones I manage do: hide them instead.

## bp calendar feed

Manage the iCal feed of a calendar

```sh
bp calendar feed [command [command options]]
```

A calendar app subscribes to the feed's secret URL, given only when the feed is made: create makes a new one and ends the previous URL; revoke ends it.

## bp calendar feed show

Say whether the calendar has a feed, and when an app last read it

```sh
bp calendar feed show <calendar>
```

## bp calendar feed create

Make a feed and print its secret URL, which ends the previous one

```sh
bp calendar feed create <calendar>
```

## bp calendar feed revoke

End the feed: apps subscribed to it stop getting the calendar

```sh
bp calendar feed revoke <calendar>
```

## bp calendar stats

Count the time my events take, by day or by month

```sh
bp calendar stats [options]
```

This week's, by day; --month and --year count a whole month or year. Counts the events of my own calendars and the invitations I accepted or answered maybe; the time is that of busy events with hours, once when they overlap.

**Flags**

| Flag | Does |
|---|---|
| `--week` | counts a week, from Monday (the default) |
| `--month` | counts a month |
| `--year` | counts a year |
| `--date <day>` | the one of this day: today (the default), tomorrow, friday, 2026-12-24, +2w... |

## bp calendar free

Find the next time a member and I are both free

```sh
bp calendar free [options] <member>
```

Within the working hours of the workspace and the next 30 days; me finds when I am free. Exit code 4 when there is none.

**Flags**

| Flag | Does |
|---|---|
| `--duration <long>` | for this long: 30m, 1h30m, up to 24h; the workspace's setting by default |
| `--after <moment>` | from this moment on: now (the default), in 2h, tomorrow, friday 14:00, 2026-12-24 08:00 |

## bp calendar app-passwords

Manage the passwords of the calendar apps that read my calendars (CalDAV)

```sh
bp calendar app-passwords [command [command options]]
```

An app signs in with my email and one of these passwords, and reads, without changing them, my calendars, the shared ones in my list and my projects'. 20 at most.

## bp calendar app-passwords list (ls)

List my app passwords, the oldest first, without the passwords

```sh
bp calendar app-passwords list
```

## bp calendar app-passwords add

Make an app password, and print it with what the app asks for

```sh
bp calendar app-passwords add <name>
```

Name it after the app or device. The password is shown only now.

## bp calendar app-passwords revoke (rm)

Revoke an app password: the apps using it can't sign in any more

```sh
bp calendar app-passwords revoke <name>
```

By its name or its id. Asks first (--yes in scripts).

[All the commands and the global flags](README.md)
