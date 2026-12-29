# bp calls

See the calls of the chats, end them, invite guests and bots

```sh
bp calls [command [command options]]
```

A chat is named as bp chats does: general, ch:general, the number of a topic's task, or its id. Starting and joining a call is done in the apps.

## bp calls list (ls)

List the calls of a chat, the latest first

```sh
bp calls list [options] <chat>
```

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |

## bp calls current

Show the call going on in a chat, and who is in it

```sh
bp calls current <chat>
```

Exit code 4 when there is none.

## bp calls end

End the call going on in a chat, for everyone

```sh
bp calls end <chat>
```

For who started it, and the admins of the chat and of the workspace. Asks first (--yes in scripts).

## bp calls guests

Manage the guests of a call: people from outside the workspace

```sh
bp calls guests [command [command options]]
```

For who started the call, in a public channel. A guest gets a link by email, which works until the call ends.

## bp calls guests list (ls)

List the guests of a call, the last invited first

```sh
bp calls guests list [options] <chat>
```

**Flags**

| Flag | Does |
|---|---|
| `--call <call>` | this call, by the id bp calls ls gives, instead of the one going on |

## bp calls guests invite

Invite people to the call going on in a public channel

```sh
bp calls guests invite <chat> <email>...
```

5 guests at most in a call. Someone invited again gets a new link, and the former one stops working.

## bp calls guests revoke (rm)

Take invitations to a call back

```sh
bp calls guests revoke [options] <chat> <email>...
```

Their link stops working, and they leave the call at once.

**Flags**

| Flag | Does |
|---|---|
| `--call <call>` | this call, by the id bp calls ls gives, instead of the one going on |

## bp calls bots

See the bots listening to the call going on, invite and remove them

```sh
bp calls bots [command [command options]]
```

The bot of an integration, to transcribe a call for example: one at most in a call. It only hears the people who accept, each asked in the apps at every call.

## bp calls bots list (ls)

List the bots invited to the call going on, or in it

```sh
bp calls bots list <chat>
```

## bp calls bots invite

Invite a bot to the call going on

```sh
bp calls bots invite [options] <chat> <bot>
```

For who started the call, and the organizer of its event. A bot is named by its name, its handle (@acme) or its id. It has a minute to join: you get a notification when it doesn't.

**Flags**

| Flag | Does |
|---|---|
| `--project, -p <project>` | the project the call is about, told to the bot when it sees it |

## bp calls bots remove (rm)

Take a bot out of the call going on, or its invitation back

```sh
bp calls bots remove <chat> [bot]
```

For who started the call, and the organizer of its event. The bot stops listening at once. Without a name, the only one there.

## bp calls backgrounds (bg)

Manage the images shown behind me in video calls

```sh
bp calls backgrounds [command [command options]]
```

A background is named by its file's name, or its id.

## bp calls backgrounds list (ls)

List my backgrounds and those shared with the workspace, the latest first

```sh
bp calls backgrounds list
```

## bp calls backgrounds add

Add images to my backgrounds

```sh
bp calls backgrounds add [options] <path>...
```

JPEG, PNG or WebP, up to 10 MB; 5 backgrounds at most, 3 of them shared.

**Flags**

| Flag | Does |
|---|---|
| `--shared` | shares them with the workspace |

## bp calls backgrounds delete (rm)

Delete backgrounds, with their images

```sh
bp calls backgrounds delete <background>...
```

Yours, or a shared one for an admin of the workspace. Asks first (--yes in scripts).

## bp calls backgrounds share

Share backgrounds of mine with the workspace

```sh
bp calls backgrounds share <background>...
```

## bp calls backgrounds unshare

Keep shared backgrounds to who added them again

```sh
bp calls backgrounds unshare <background>...
```

[All the commands and the global flags](README.md)
