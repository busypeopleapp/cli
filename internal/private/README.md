# private

The private chats of a workspace (direct chats, groups, private channels), end-to-end encrypted, for the rest of bp: it opens the messages read from the API in place, so that lists, threads, pins and the live client show them as any other, and seals what is posted. The groups and the cryptography are in [`e2ee`](../e2ee/README.md).

## Usage

```go
chats := private.New(st, ws, client, workspaceID) // refs.Resolver.Private() has one
chats.Open(ctx, chat.Id, messages)                // in place
shown := private.Fold(messages)                   // the reactions put on their messages
sealed, err := chats.Seal(ctx, chat, id, &e2ee.Content{Body: "Hello"})
```

| Function / type                      | Does                                                                                                                   |
|--------------------------------------|------------------------------------------------------------------------------------------------------------------------|
| `Is`                                 | Whether the messages of a chat are encrypted                                                                           |
| `Chats.Ready`                        | Opens the keys of this machine, and tells why it can't take part: not a device, keys locked                            |
| `Chats.Open`, `Content`              | Opens messages in place: their text, files and voice go where those of the other chats are; what a message opened said |
| `Chats.Problem`                      | What kept messages from being read, for a notice next to them                                                          |
| `Chats.Reveal`, `Revealed`, `Unseal` | The name, type and size of an encrypted file, from the message that had it; its content, decrypted                     |
| `Chats.Seal`                         | Encrypts a message with the latest key of the chat                                                                     |
| `Chats.Follow`, `FollowAll`          | Brings the encryption of a chat, or of those that changed, up to date                                                  |
| `Fold`, `ReactionOf`                 | Reactions are messages of their own: puts them on the messages they are about; the one a message carries               |
| `Failure`, `Encrypted`, `Label`      | Why a message didn't open (`NoDevice`, `MissingKey`, `Invalid`), and what to show in its place                         |
| `Explain`                            | What to do about an error of the encryption, with its exit code                                                        |
| `Policy`, `PolicyOf`, `Setting*`     | What the settings of a workspace say of its private chats                                                              |
| `SealedName`, `SealedType`           | What the server is told of an encrypted file                                                                           |

- **Keys** are only opened when something encrypted is met: a passphrase is asked for then. `bp chat` calls `Ready` before its view starts, which can't ask.
- **Without being a device**, or once revoked, the messages whose keys are on this machine still open; nothing is sent.
- **Upkeep:** a command on a private chat follows that chat, `bp chat` and `bp e2ee sync` all of them. Other commands don't touch the groups.
- **Files** open by their id only on a machine that read their message: the key is in it.
- **Completion** uses the keys there are, and asks the server for none.

Its tests run bp against `testhelpers.PrivateChats`, with another member (`testhelpers.Peer`) that shares none of bp's code.

## Dependencies

[`app`](../app/README.md), [`e2ee`](../e2ee/README.md), [`exitcode`](../exitcode/README.md), [`i18n`](../i18n/README.md), [`session`](../session/README.md), the server's `pkg/api`.
