# chats

`bp chats` (`bp ch`): the channels, groups, topics and direct chats of the workspace, their members and bans, and the user's own settings for them. Messages come with `bp messages`, the full-screen client with `bp chat`.

## Usage

```go
commands := []app.CommandFunc{chats.Command}
```

```sh
bp ch                                    # my chats; a view in a terminal
bp ch ls --unread
bp ch dir --sort members                 # the public channels
bp ch show general                       # details, members, pins
bp ch show @ada@example.com              # my direct chat with her
bp ch create launch --visibility closed --member ada@example.com
bp ch create board --visibility private
bp ch group ada@example.com bob@example.com --name Lunch
bp ch dm ada@example.com
bp ch update launch --archived
bp ch m add launch bob@example.com
bp ch m role launch bob@example.com --role admin
bp ch prefs general --mute "tomorrow 9:00" --notify mentions
bp ch read general
```

| Command                                   | Alias               | Arguments and flags                                                                      | Does                                                       |
|-------------------------------------------|---------------------|------------------------------------------------------------------------------------------|------------------------------------------------------------|
| `bp chats list`                           | `bp ch ls`, `bp ch` | `--unread/-u`, `--kind/-k`, `--hidden`, `--archived`, `--limit/-L`, `--all`              | My chats, the latest active first                          |
| `bp ch directory`                         | `bp ch dir`         | `--name`, `--sort name\|members`, `--limit/-L`, `--all`                                  | The public channels                                        |
| `bp ch show`                              |                     | `<chat>`, `--web/-W`                                                                     | Details, first members, pins                               |
| `bp ch create`                            | `bp ch new`         | `<name>`, `--visibility/-V`, `--description`, `--member`, `--members-invite`             | Creates a channel                                          |
| `bp ch group`                             |                     | `<member>...`, `--name`                                                                  | Creates a group                                            |
| `bp ch dm`                                |                     | `<member>`                                                                               | Opens the direct chat with a member, made if there is none |
| `bp ch update`                            | `bp ch edit`        | `<chat>`, `--name`, `--description`, `--visibility/-V`, `--members-invite`, `--archived` | Changes a channel, renames a group                         |
| `bp ch delete`                            | `bp ch rm`          | `<chat>`                                                                                 | Deletes it, once confirmed                                 |
| `bp ch join`, `leave`                     |                     | `<chat>`                                                                                 | Joins a public channel, leaves a chat                      |
| `bp ch members list`, `add`, `rm`, `role` | `bp ch m`           | `<chat> [member...]`, `--role/-r admin\|member`                                          | Members and their role                                     |
| `bp ch bans list`, `add`, `rm`            |                     | `<chat> [member...]`                                                                     | Bans from a channel                                        |
| `bp ch prefs`                             |                     | `<chat>`, `--mute on\|off\|<when>`, `--notify all\|mentions\|none`, `--hide`             | Shows or changes my settings of it                         |
| `bp ch notifications get`, `set`          | `bp ch n`           | `--email batched\|daily\|off`                                                            | Emails about the messages not read                         |
| `bp ch read`                              |                     | `<chat>`, `--thread/-t <message>`                                                        | Marks it read, or a thread                                 |

- **Chats** are named as `refs.Resolver.Chat` reads them: a name (case ignored), `ch:name` or `'#name'` for a channel, `@` and a member for a direct chat, the number of a topic's task, or an id.
- **`list`** reads `GET /chats`, and `GET /chats/sync` for the counts of messages, mentions and threads not read. In the interactive mode, Enter or `o` shows a chat, `r` marks it read, `m` mutes or unmutes it, `w` opens it in the browser.
- **Encryption:** groups, direct chats and private channels are end-to-end encrypted, and this machine starts the encryption of those it creates: it must be a device of the user ([`bp e2ee`](../e2ee/README.md)). `members add`, `rm` and `bans add` change who has the keys too; when this machine can't, they say that the app of a member will. A channel is private from its creation, or never.
- **`leave`** asks first when only an invitation lets the user back in. A direct chat is hidden (`prefs --hide`), not left.
- **`read`** marks up to the chat's last change; replies are numbered with the chat's messages, so a thread too.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md), [`memberscmd`](../../memberscmd/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`private`](../../private/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), [`when`](../../when/README.md).
