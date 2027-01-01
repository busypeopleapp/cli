# chatview

The full-screen chat client of [`bp chat`](../commands/chat/README.md): the user's chats on the left, the messages of the one open on the right, live, a thread in their place when one is opened, and the text being written under them.

## Usage

```go
env, _ := st.Printer.Views()
env.Images = st.Printer.ViewImages()
view := chatview.New(ctx, env, conversation.Client{St: st, WS: ws, R: r}, chatview.Options{Chat: first, Watch: true})
_, err := env.Run(ctx, view)
```

| Function / type | Does                                                                                                    |
|-----------------|---------------------------------------------------------------------------------------------------------|
| `View`, `New`   | The Bubble Tea model; it calls the API through the `conversation.Client`, and ends its reads with `ctx` |
| `Options`       | The chat opened first (`Chat`), whether changes are followed (`Watch`: off in tests)                    |

The keys go to one of three parts:

| Part     | Keys                                                                                                                                                                                                                                                                                                                                                        |
|----------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Text     | Enter sends, Alt+Enter (Shift+Enter, Ctrl+J) starts a line, Tab completes the name after `@` then goes to the next one, or goes to the chats, Ctrl+F sends a file with the text, Ctrl+P posts a poll, Ctrl+E opens the editor, Esc leaves an answer or a change, then goes to the messages (Up too, without text)                                           |
| Messages | Up and Down select, `g` and `G` the first and last, Enter or `o` opens the thread, `r` answers, `+` reacts (1 to 6, or an emoji; the same again takes it back), `e` changes, `d` deletes, `p` pins or unpins, `v` votes on a poll, `a` then a number uses a button of a bot, `c` copies, `w` opens the browser, `i` or Tab writes, Esc goes back, `q` quits |
| Chats    | Up and Down select, Enter or `o` opens, `/` filters, `w` opens the browser, Tab writes, `q` quits                                                                                                                                                                                                                                                           |
| All      | Page Up and Page Down scroll, Alt+Up and Alt+Down open the previous and next chat, Ctrl+C quits                                                                                                                                                                                                                                                             |

- **Live:** [`live`](../live/README.md) says when any chat of the workspace changed (every 5 s without the realtime socket); the list and the messages shown are then read again, so edits, reactions and pins show too.
- **Presence:** the person of a direct chat has a mark in the list, ● online, ○ away, × do not disturb, none offline, and their status in the header. It is read with the chats, and changes as the socket tells it.
- **Read:** a chat is marked read up to its latest message when that message is in sight and the terminal has the focus (terminals that tell). What was new when the chat opened is under a "new" line.
- **Older messages** are read 50 at a time, past the first one shown.
- **Rendering:** each message goes through `output.Printer.Piece`, in a command, kept until its text or the width changes; its pictures come after its text.
- **Drafts:** a text left in a chat or thread is there when it opens again, until bp quits. A text the server refused stays to be sent again.
- **Polls:** `v` then the number of an option votes at once when the poll takes one choice, the same again takes the vote back; when it takes several, the numbers choose and Enter votes. Ctrl+P asks for the question (the text written), the options and whether several can be chosen; `bp poll create` has the rest.
- **Buttons:** `a` then the number of a button under a bot's message uses it, as it was on the screen when `a` was typed; the message selected says so under its buttons. A disabled one shows dimmed, and can't be chosen. What bp shows itself (a page, a task, a chat, an event, a project, the reminders, an integration) asks where to open: `o` in bp, `w` on the web. In bp, a chat opens in the view; the others run their command (`State.RunInside`) on the terminal the view hands over, and leaving it comes back to the chat. A site and an integration's own settings open in the browser.
- **Dimmed messages:** a message its bot dimmed, once what it asks for is done, shows in the terminal's dim style, and as usual while it is selected or without colors. Its buttons keep working.
- **Bots that only send:** in a direct chat with one, a notice takes the place of the text, and its messages can't be answered. It is read with the chats.
- **Forms:** a button that opens a form gets the terminal for its questions ([`formview`](../formview/README.md)). What the end of the form opens is then asked as for a button.
- **Narrow terminals** (under 76 columns) show the chats or the messages, not both.
- **Private chats** are read and written as the others, once this machine is a device of the user (see [`private`](../private/README.md)); else the header and the last line say why not. While the view is open, it keeps the encryption of all of them up to date: it joins those it was let in, and lets in the devices of the others. They have no polls.

**Tests** run the view on the API of a fake instance, through `Update` and the commands it returns.

## Dependencies

[`botforms`](../botforms/README.md), [`formview`](../formview/README.md), [`conversation`](../conversation/README.md), [`live`](../live/README.md), [`output`](../output/README.md) (through the `State`'s printer), [`private`](../private/README.md), [`refs`](../refs/README.md), [`richtext`](../richtext/README.md), [`tui`](../tui/README.md), the server's `pkg/api` and `pkg/realtime`, [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles), [Lip Gloss](https://github.com/charmbracelet/lipgloss).
