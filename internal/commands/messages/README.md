# messages

`bp messages` (`bp msg`): the messages of a chat, listed and followed as they come, sent with files, changed, deleted, pinned and reacted to, and searched, and the buttons of bots under them, used. The chats themselves are [`bp chats`](../chats/README.md).

## Usage

```go
commands := []app.CommandFunc{messages.Command}
```

```sh
bp msg ls general                                    # the latest 30, oldest first
bp msg ls general --since yesterday
bp msg ls general --thread 42                        # a message and its replies
bp msg ls general -f                                 # and the next ones, until Ctrl+C
bp --jsonl msg ls general -f | jq -r .body
bp msg send general Lunch at noon, @bob@example.com?
make test 2>&1 | bp msg send general --thread 42
bp msg send general -a report.pdf -a photo.png
bp msg edit general 42                               # in the editor
bp msg react general 42 🎉
bp msg act general 42 1                              # the first button under it
bp msg search release notes --from me
```

| Command                   | Alias         | Arguments and flags                                                                                             | Does                                                   |
|---------------------------|---------------|-----------------------------------------------------------------------------------------------------------------|--------------------------------------------------------|
| `bp messages list`        | `bp msg ls`   | `<chat>`, `--since`, `--thread/-t`, `--follow/-f`, `--limit/-L`, `--all`                                        | The latest messages, oldest first                      |
| `bp msg send`             | `bp msg s`    | `<chat> [text...]`, `--attach/-a`, `--thread/-t`, `--reply-to/-r`, `--body/-b`, `--body-file/-F`, `--editor/-e` | Sends a message                                        |
| `bp msg edit`             | `bp msg e`    | `<chat> <message> [text...]`, `--body/-b`, `--body-file/-F`, `--editor/-e`                                      | Changes a message of mine                              |
| `bp msg delete`           | `bp msg rm`   | `<chat> <message>`                                                                                              | Deletes it, once confirmed                             |
| `bp msg history`          | `bp msg h`    | `<chat> <message>`                                                                                              | Its previous texts                                     |
| `bp msg react`, `unreact` |               | `<chat> <message> <emoji>`                                                                                      | Adds or takes back my reaction                         |
| `bp msg act`              |               | `<chat> <message> <button>`, `--web/-W`, `--no-browser`, `--wait`                                               | Uses a button of a bot's message, or fills in its form |
| `bp msg pin`, `unpin`     |               | `<chat> <message>`                                                                                              | Pins it for everyone, or unpins it                     |
| `bp msg pins`             |               | `<chat>`                                                                                                        | The pinned messages                                    |
| `bp msg search`           | `bp msg find` | `<words...>`, `--chat/-c`, `--from`, `--limit/-L`, `--all`                                                      | Messages of every chat I read                          |

- **Messages** are named by their number in the chat, which `list` shows, or by their id (`refs.Resolver.MessageRef`). A reply in a thread is found by its number as long as the server keeps the chat's changes; its id always works. `--thread` with the number of a reply means its thread.
- **Output:** for reading in the interactive mode (names for mentions, pictures drawn, reactions, polls), a row a message otherwise, its text on one line; `--jsonl` keeps the text as it is.
- **Buttons** of bots (`payload.actions`) are listed under their message with their number, where they lead (the whole address of a site) and whether they expired or who used them. The number is their place in the message, whoever reads it: the ones left out (unknown to this bp, malformed, or for the admins of the workspace when the user isn't one) count. `act` tells the bot, or opens where the button leads. In the interactive mode it asks where to open what bp shows itself, `o` in bp or `w` on the web, and opens the rest in the browser; `--web` opens the browser without asking, and `--no-browser` prints the link, as the plain and JSON modes do. A disabled button only shows its name, dimmed, or followed by `(disabled)` without colors. `act` refuses a site that is not https, and exits 6 for a button that is disabled, expired or was used, and when the bot doesn't answer for now: the message says which. The JSON modes give the buttons as the server does. Listing never uses one.
- **Bots that only send:** the server refuses what is written to them in a direct chat, exit code 6.
- **`pins`** gives in the JSON modes who pinned each message and when, with the message in `message`.
- **Dimmed messages** of bots (`payload.dimmed`), once what they ask for is done, show in the terminal's dim style, and so does each version in `history`. Without colors they show as usual: the bot's text says what happened. The JSON modes give the field as the server does.
- **Forms:** a button that opens a form asks its questions on a terminal ([`formview`](../../formview/README.md)), and prints the form otherwise, once the bot gave it or `--wait` (70 s) is over: [`bp forms`](../forms/README.md) sends it.
- **`--follow`** reads the chat's changes (`GET /chats/{id}/events`) each time the realtime socket announces one, and when it connects again, so nothing is missed: see [`live`](../../live/README.md). Messages changed or deleted, or with a button just used, are printed again. The replies of every thread are shown too, marked in a terminal and with their `thread_root` in `--jsonl`; the reactions only in the interactive mode, as the lists have a message a row. When the server no longer has the changes since the last one read, it goes on with the messages posted since.
- **The text** sent is the arguments, else `--body`, `--body-file` or `--editor`, else what is piped to bp, else the editor in the interactive mode. A message with files needs none, and stdin is then only read when a flag says so.
- **Mentions:** `@ada@example.com` and `@"Ada Lovelace"` become mentions, but in code; one naming nobody stays as typed, and bp says so. `@channel` and `@here` are read by the server.
- **Files** are uploaded for the chat first ([`upload`](../../upload/README.md)), and deleted when the message is refused.
- **Private chats** (direct chats, groups, private channels) are end-to-end encrypted: their messages, files and reactions are read and sent as the others once this machine is a device of the user ([`bp e2ee`](../e2ee/README.md)), else they show as encrypted and a notice says why. What was sent before the machine was let in needs the key backup. Reactions are messages the lists leave out, but they take numbers. The server can't search these chats.

## Dependencies

[`app`](../../app/README.md), [`botforms`](../../botforms/README.md), [`formview`](../../formview/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md), [`live`](../../live/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`private`](../../private/README.md), [`refs`](../../refs/README.md), [`richtext`](../../richtext/README.md), [`session`](../../session/README.md), [`when`](../../when/README.md), `busypeople.tech/server/pkg/realtime`.
