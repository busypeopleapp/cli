# bp events (ev)

The events of the calendars, and my invitations

```sh
bp events [command [command options]]
```

An event is named by its id, which bp events ls and the completion give. The occurrences of one that repeats share its id: --occurrence names one of them, by its day.

## bp events list (ls)

List the events of a calendar, or of all those I show

```sh
bp events list [options] [calendar]
```

The next 30 days without --from and --to. bp calendar shows them full screen, bp projects calendar those of a project.

**Flags**

| Flag | Does |
|---|---|
| `--from <day>` | from this day: today (the default), 2026-12-01, -7d... |
| `--to <day>` | up to this day, excluded, 366 days after --from at most |

## bp events show

Show an event, who is invited and their answers

```sh
bp events show [options] <event>
```

One that repeats shows its first occurrence and the next one; --occurrence shows another.

**Flags**

| Flag | Does |
|---|---|
| `--occurrence <day>` | the occurrence of this day: friday, 2026-12-24, 2026-12-24 09:00 |
| `--web, -W` | opens it in the browser rather than showing it |

## bp events create (add, new)

Create an event, and invite people

```sh
bp events create [options] <title>
```

--start is required; it lasts an hour without --end or --duration. A day without a time makes an event of the whole day. Those invited get an email.

**Flags**

| Flag | Does |
|---|---|
| `--calendar <calendar>` | adds it to this calendar, my default one otherwise |
| `--attendee <person>` | invites this person, a member or any email address; repeated for several |
| `--start <moment>` | starts at this moment: tomorrow 14:00, friday, 2026-12-24 09:00, in 2h |
| `--end <moment>` | ends at this moment: 15:30, friday 18:00; the last day of one of whole days |
| `--duration <long>` | lasts this long, in place of --end: 45m, 1h30m, 2d |
| `--all-day` | lasts whole days (=false: has hours) |
| `--repeat <rule>` | repeats by this rule: daily, weekdays, weekly, monthly, yearly, none, or an RFC 5545 one (FREQ=WEEKLY;BYDAY=MO,WE;COUNT=10) |
| `--location <there>` | takes place there |
| `--call` | has a call, joined in the apps (=false: none) |
| `--busy` | makes me busy, as events with hours do by default (=false: I stay free) |
| `--private` | shows others only when I am busy (=false: what it says too) |
| `--status <state>` | is in this state: confirmed, tentative or cancelled |
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp events update (edit)

Change an event, or one or more occurrences of it

```sh
bp events update [options] <event>
```

Only the flags given change; an empty text clears it. --start with a time alone keeps the day, with a day alone keeps the time; the event keeps how long it lasts. Of an event that repeats, --occurrence changes one, --scope all the whole: new times or another repeat then forget the occurrences changed or deleted on their own. Those invited get an email, and are asked again when the time changes.

**Flags**

| Flag | Does |
|---|---|
| `--occurrence <day>` | changes the occurrence of this day: friday, 2026-12-24, 2026-12-24 09:00 |
| `--scope <what>` | what of an event that repeats: one (the default with --occurrence), following (that one and those after it) or all |
| `--title <title>` | its new title |
| `--attendee <person>` | invites this person too, a member or any email address; repeated for several |
| `--remove-attendee <person>` | no longer invites this person; repeated for several |
| `--start <moment>` | starts at this moment: tomorrow 14:00, friday, 2026-12-24 09:00, in 2h |
| `--end <moment>` | ends at this moment: 15:30, friday 18:00; the last day of one of whole days |
| `--duration <long>` | lasts this long, in place of --end: 45m, 1h30m, 2d |
| `--all-day` | lasts whole days (=false: has hours) |
| `--repeat <rule>` | repeats by this rule: daily, weekdays, weekly, monthly, yearly, none, or an RFC 5545 one (FREQ=WEEKLY;BYDAY=MO,WE;COUNT=10) |
| `--location <there>` | takes place there |
| `--call` | has a call, joined in the apps (=false: none) |
| `--busy` | makes me busy, as events with hours do by default (=false: I stay free) |
| `--private` | shows others only when I am busy (=false: what it says too) |
| `--status <state>` | is in this state: confirmed, tentative or cancelled |
| `--body, -b <Markdown>` | the text, in Markdown |
| `--body-file, -F <file>` | reads the text, in Markdown, from this file; - reads stdin |
| `--editor, -e` | writes the text in the editor ($VISUAL, $EDITOR or the editor preference) |

## bp events delete (rm)

Delete an event, or one or more occurrences of it

```sh
bp events delete [options] <event>
```

Those invited get an email. To take an invitation out of my calendar, bp events answer --remove. Asks first (--yes in scripts).

**Flags**

| Flag | Does |
|---|---|
| `--occurrence <day>` | deletes the occurrence of this day: friday, 2026-12-24, 2026-12-24 09:00 |
| `--scope <what>` | what of an event that repeats: one (the default with --occurrence), following (that one and those after it) or all |

## bp events answer

Answer an invitation

```sh
bp events answer [options] <event> <yes|no|maybe>
```

For an event that repeats, the answer is to all of it, or to the one --occurrence names. The organizer is told.

**Flags**

| Flag | Does |
|---|---|
| `--occurrence <day>` | answers for the occurrence of this day only: friday, 2026-12-24, 2026-12-24 09:00 |
| `--comment <note>` | adds a note for the organizer, up to 500 characters |
| `--remove` | with no: takes the event out of my calendar too |

## bp events invitations (inv)

List the events I am invited to and have not answered

```sh
bp events invitations [options]
```

Those of the coming year without --from and --to; an event that repeats shows once, at its next occurrence with that answer. In the interactive mode, y, m and n answer yes, maybe or no to all of the event selected.

**Flags**

| Flag | Does |
|---|---|
| `--from <day>` | from this day: today (the default), 2026-12-01, -7d... |
| `--to <day>` | up to this day, excluded, 366 days after --from at most |
| `--answer <so>` | those I answered so instead: yes, no, maybe, or any |

## bp events call

See the call of an event, end it, and manage its bots

```sh
bp events call [command [command options]]
```

For its organizer and those invited. Starting and joining it is done in the apps: bp events show --web opens the event there.

## bp events call show

Say where the call of an event stands, and who is in it

```sh
bp events call show [options] <event>
```

**Flags**

| Flag | Does |
|---|---|
| `--occurrence <day>` | the call of the occurrence of this day: friday, 2026-12-24; the one now or the next otherwise |

## bp events call end

End the call of an event, for everyone

```sh
bp events call end [options] <event>
```

For who started it and the organizer of the event. Asks first (--yes in scripts).

**Flags**

| Flag | Does |
|---|---|
| `--occurrence <day>` | the call of the occurrence of this day: friday, 2026-12-24; the one now or the next otherwise |

## bp events call bots

See the bots listening to the call going on, invite and remove them

```sh
bp events call bots [command [command options]]
```

The bot of an integration, to transcribe a call for example: one at most in a call. It only hears the people who accept, each asked in the apps at every call.

## bp events call bots list (ls)

List the bots invited to the call going on, or in it

```sh
bp events call bots list [options] <event>
```

**Flags**

| Flag | Does |
|---|---|
| `--occurrence <day>` | the call of the occurrence of this day: friday, 2026-12-24; the one now or the next otherwise |

## bp events call bots invite

Invite a bot to the call going on

```sh
bp events call bots invite [options] <event> <bot>
```

For who started the call, and the organizer of its event. A bot is named by its name, its handle (@acme) or its id. It has a minute to join: you get a notification when it doesn't.

**Flags**

| Flag | Does |
|---|---|
| `--project, -p <project>` | the project the call is about, told to the bot when it sees it |
| `--occurrence <day>` | the call of the occurrence of this day: friday, 2026-12-24; the one now or the next otherwise |

## bp events call bots remove (rm)

Take a bot out of the call going on, or its invitation back

```sh
bp events call bots remove [options] <event> [bot]
```

For who started the call, and the organizer of its event. The bot stops listening at once. Without a name, the only one there.

**Flags**

| Flag | Does |
|---|---|
| `--occurrence <day>` | the call of the occurrence of this day: friday, 2026-12-24; the one now or the next otherwise |

## bp events stream (watch)

Print the realtime events of the workspace as they come

```sh
bp events stream [options]
```

For scripts and debugging, until Ctrl+C: what the apps receive when something changes, not only in calendars. Events mostly carry ids, to read through the API (bp api). With --jsonl, one JSON object a line. The server sends an event once: those of a lost connection are missing, which is told on stderr. --kind takes a kind (project.event) or the start of several (document), and can be repeated.

**Flags**

| Flag | Does |
|---|---|
| `--kind <kind>` | only the events of this kind |

[All the commands and the global flags](README.md)
