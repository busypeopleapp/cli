# conversation

What bp's commands about messages share: their text for people, and the calls that change them. [`bp messages`](../commands/messages/README.md), [`bp poll`](../commands/poll/README.md), [`bp chats`](../commands/chats/README.md) and [`bp chat`](../chatview/README.md) use it; reading messages is in [`refs`](../refs/README.md).

## Usage

```go
text := conversation.NewText(st.Locale)
text.Names, _ = r.MemberNames(ctx, text.Names, conversation.People(messages...)...)
markdown := text.Markdown(messages, nil)

calls := conversation.Client{St: st, WS: ws, R: r}
body, nobody, err := calls.Named(ctx, `Lunch, @"Ada Lovelace"?`)
m, err := calls.Post(ctx, chat, api.ChatsPostMessageInput{Body: body}, []string{"menu.pdf"})
```

| Function / type                                                        | Does                                                                                                                                                                                                         |
|------------------------------------------------------------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Text`, `NewText`                                                      | Writes messages with the names it is given (`Names`), the numbers of those already written (`Numbers`), and who voted in polls (`Voters`)                                                                    |
| `Text.Markdown`                                                        | Messages for reading: who, when, number, text, poll, files, buttons, reactions, replies                                                                                                                      |
| `Text.Blocks`, `Marks`, `Author`, `Person`, `Body`, `Line`, `Mentions` | The parts of a message: its paragraphs, what its title says (answers, edited, pinned...), its text, or all on one line                                                                                       |
| `People`                                                               | The members messages show, whose names to read                                                                                                                                                               |
| `Actions`, `Action`, `ForAdmins`, `Used`                               | The buttons of a bot's message, read from its payload: those bp doesn't know or that lack something are left out, their numbers kept. A `Disabled` one has no target: it only shows its name                 |
| `Text.Shown`, `Leads`                                                  | The buttons the reader sees (`Text.Admin` for those of the admins; `Hint` and `Hinted` say how to use those of one message); where one leads, in words                                                       |
| `Text.Dimmed`                                                          | Whether a message is shown dimmed: its payload says so (`dimmed`), and its author is a bot (`Text.Bot`, from `refs.Resolver.Bot`). `Markdown` marks it for the printer, which dims it where there are colors |
| `Client.Action`, `Use`                                                 | The button of a number, or why it doesn't work; tells its bot, or gives the link to open                                                                                                                     |
| `Client.Refused`, `RefusedError`                                       | Why the server refuses a button or its form, from the type of its error: over, or its bot away for now; the message of the server for the others                                                             |
| `Action.Viewable`, `Command`, `Places`                                 | Whether bp shows what a button leads to, the command that does, and the keys that answer where to open it (in bp, on the web)                                                                                |
| `Opens`                                                                | What the end of a form opens, as the target of a button; [`botforms`](../botforms/README.md) opens the form of a button (`TargetForm`)                                                                       |
| `Clean`, `CleanLines`                                                  | A text people or bots wrote on one line, without control characters, escape sequences nor what reorders characters; the same, its lines kept                                                                 |
| `Moment`, `Escape`                                                     | A time in local time; a name safe in Markdown                                                                                                                                                                |
| `Client.Post`                                                          | Uploads files for the chat, then posts the message with them; they are deleted when it is refused. Encrypts both in a private chat, again when its encryption started over meanwhile                         |
| `Client.Edit`, `Delete`, `React`, `Pin`                                | Changes a message, its reactions, its pin; in a private chat, a reaction is a message of its own, and only a message read before can be edited                                                               |
| `Client.Vote`, `AddOption`, `ClosePoll`                                | Votes on a poll in place of the votes given (none takes them back), adds an option, closes it                                                                                                                |
| `Poll`, `PollOptions`, `Choices`                                       | A poll to post; its options, checked; the options an answer names, by text or number                                                                                                                         |
| `Client.TakesPolls`                                                    | Refuses the private chats, which have no polls                                                                                                                                                               |
| `Client.MarkRead`                                                      | Marks a chat, or a thread, read up to a change                                                                                                                                                               |
| `Client.Named`                                                         | The members a text names (`@ada@example.com`, `@"Ada Lovelace"`), as the server reads mentions; returns those nobody has                                                                                     |

`Text` calls no API, and is not safe for concurrent use.

## Dependencies

[`app`](../app/README.md), [`blocks`](../blocks/README.md), [`e2ee`](../e2ee/README.md), [`exitcode`](../exitcode/README.md), [`i18n`](../i18n/README.md), [`output`](../output/README.md), [`private`](../private/README.md), [`refs`](../refs/README.md), [`session`](../session/README.md), [`upload`](../upload/README.md), the server's `pkg/api`.
