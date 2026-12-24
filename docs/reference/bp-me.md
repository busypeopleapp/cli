# bp me

Show my profile, and manage my account: password, second factors, sessions, apps, data

```sh
bp me [command [command options]]
```

Alone, shows my profile in this workspace. My encryption identity and my devices are in bp e2ee, my status in bp presence.

## bp me update

Change my position in the workspace, my language and my time zone

```sh
bp me update [options]
```

The position is the workspace's; the language, that of the mails and calendar feeds, and the time zone follow me in all my workspaces. An empty value clears the position, or takes the time zone of the device: --position "". My name is changed by the admins of the workspace.

**Flags**

| Flag | Does |
|---|---|
| `--position <value>` | what I do in the workspace, such as Designer |
| `--locale <language>` | the language BusyPeople writes to me in, such as fr_FR |
| `--timezone <zone>` | my time zone, such as Europe/Paris |

## bp me picture (pic)

Set or remove my picture in this workspace

```sh
bp me picture [command [command options]]
```

## bp me picture set

Set my picture

```sh
bp me picture set <file>
```

A square JPEG, PNG, WebP or GIF, of 128 to 2048 pixels a side, up to 5 MB; - reads it from stdin.

## bp me picture delete (rm)

Remove my picture

```sh
bp me picture delete
```

## bp me password (pw)

Change my password, or set a first one

```sh
bp me password [options]
```

Asks for the current password and the new one, never taken from the command line: with --stdin, they are its first and second lines (the new one alone for an account without password). My other sessions end, unless --keep-sessions; this one stays.

**Flags**

| Flag | Does |
|---|---|
| `--stdin` | reads the passwords from the standard input |
| `--keep-sessions` | keeps my other sessions open |

## bp me confirm

Confirm it is me, for the changes that need a recent sign-in

```sh
bp me confirm [options]
```

Good for five minutes. In a terminal, those changes ask for it by themselves; a script runs this first, with my password (--stdin) or a code of my authenticator app (--code). Otherwise the browser asks, with any method I sign in with.

**Flags**

| Flag | Does |
|---|---|
| `--stdin` | reads my password from the standard input |
| `--code <code>` | a code of my authenticator app |
| `--browser` | confirms in the browser, without asking how |
| `--no-browser` | don't open the browser: open the link on any device, then type the code it shows |

## bp me sessions (ss)

See where I am signed in, and end sessions

```sh
bp me sessions [command [command options]]
```

In every workspace. bp auth logout ends the one of this bp.

## bp me sessions list (ls)

List my sessions: this one first, then the last used

```sh
bp me sessions list [options]
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp me sessions end

End one of my sessions: it is signed out at once

```sh
bp me sessions end <session>
```

## bp me sessions end-others

End all my sessions but this one, in every workspace

```sh
bp me sessions end-others
```

Needs a recent sign-in: see bp me confirm.

## bp me mfa

Manage my second factors: authenticator app, security keys, recovery codes

```sh
bp me mfa [command [command options]]
```

Security keys and passkeys are added in the web app: they need a browser. Changes need a recent sign-in: see bp me confirm.

## bp me mfa list (ls)

List my second factors, and the browsers that skip them

```sh
bp me mfa list
```

## bp me mfa totp

Add an authenticator app

```sh
bp me mfa totp [options]
```

Shows a QR code to scan with the app, and its key to type instead, then asks for a code the app shows (a line of the standard input in scripts). My first factor comes with recovery codes, shown only then.

**Flags**

| Flag | Does |
|---|---|
| `--name <name>` | the name of the app among my factors (default: Authenticator app) |

## bp me mfa recovery-codes (codes)

Replace my recovery codes, and print the new ones

```sh
bp me mfa recovery-codes
```

## bp me mfa delete (rm)

Remove a second factor, or stop trusting a browser

```sh
bp me mfa delete <factor>
```

By its name or its id. Without the last factor, the recovery codes and the trusted browsers go too.

## bp me identities (id)

Manage the sign-in providers linked to my account

```sh
bp me identities [command [command options]]
```

A provider is linked in the web app, in my preferences, or by signing in with it.

## bp me identities list (ls)

List the providers linked to my account

```sh
bp me identities list
```

## bp me identities unlink

Unlink a provider: it no longer signs me in

```sh
bp me identities unlink <provider>
```

By its name, or the id of the link. My last way to sign in can't go: set a password first.

## bp me apps

Manage the apps I connected to this workspace

```sh
bp me apps [command [command options]]
```

An app, such as an assistant, acts as me with the access I gave it. It is named by its name, or its id.

## bp me apps list (ls)

List my connected apps, the latest first

```sh
bp me apps list
```

## bp me apps calls

List what an app did as me, the latest first

```sh
bp me apps calls [options] <app>
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp me apps disconnect (rm)

Disconnect an app: it loses its access at once

```sh
bp me apps disconnect <app>
```

## bp me setup

Show what is left to set up for me in this workspace

```sh
bp me setup [options]
```

The checklist of the web app's home, each step read from what I did. One change at a time: skip a step, bring it back, hide the checklist (--dismiss=false shows it again), or start it over.

**Flags**

| Flag | Does |
|---|---|
| `--skip <step>` | skips this step |
| `--unskip <step>` | brings this skipped step back |
| `--dismiss` | hides the checklist |
| `--reset` | starts the checklist over |

## bp me export

Get a copy of my data in this workspace

```sh
bp me export [command [command options]]
```

A ZIP archive of what is mine: profile, messages, tasks, pages, files... It is built within minutes, and kept 7 days.

## bp me export create (new)

Ask for an export of my data

```sh
bp me export create
```

A mail and a notification tell when it is ready. One an hour.

## bp me export list (ls)

List my exports, of every workspace, the latest first

```sh
bp me export list
```

## bp me export download (dl)

Download an export: the latest that is ready, or the one given

```sh
bp me export download [options] [export]
```

To the current folder, or to the file or folder of --output (- for stdout). A file already there is replaced once confirmed (--yes in scripts).

**Flags**

| Flag | Does |
|---|---|
| `--output, -o <path>` | writes to this path: a file, a folder, or - for stdout |

## bp me erase

Leave this workspace for good, and erase my data from it

```sh
bp me erase [options]
```

At once, and for good: my messages and comments are erased, what only I could see is deleted, and what I shared (pages, tasks, events) stays without my name. My account and my other workspaces stay. Export my data first with bp me export create. It asks twice: a question, then the workspace's slug to type; a script gives --yes and --confirm.

**Flags**

| Flag | Does |
|---|---|
| `--confirm <slug>` | the slug of the workspace, to confirm without being asked |

[All the commands and the global flags](README.md)
