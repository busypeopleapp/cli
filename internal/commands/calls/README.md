# calls

`bp calls`: the calls of the chats, who is in them, their guests and bots, and the images shown behind people on video. Starting and joining a call is done in the apps.

## Usage

```go
commands := []app.CommandFunc{calls.Command}
```

```sh
bp calls ls general
bp calls current general || echo "no call"
bp calls end general
bp calls guests invite general zoe@example.org
bp calls guests rm general zoe@example.org
bp calls bots invite general @acme --project store
bp calls bg add office.png --shared
```

| Command                        | Alias                 | Arguments and flags           | Does                                                     |
|--------------------------------|-----------------------|-------------------------------|----------------------------------------------------------|
| `bp calls list`                | `bp calls ls`         | `<chat>`, `--limit`, `--all`  | The calls of a chat, the latest first                    |
| `bp calls current`             |                       | `<chat>`                      | The call going on, and who is in it; exits 4 without one |
| `bp calls end`                 |                       | `<chat>`                      | Ends the call going on for everyone, once confirmed      |
| `bp calls guests list`         | `bp calls guests ls`  | `<chat>`, `--call`            | The guests of a call, those no longer invited too        |
| `bp calls guests invite`       |                       | `<chat> <email>...`           | Invites people to the call going on, by email            |
| `bp calls guests revoke`       | `bp calls guests rm`  | `<chat> <email>...`, `--call` | Takes invitations back                                   |
| `bp calls bots list`           | `bp calls bots ls`    | `<chat>`                      | The bots invited to the call going on, or in it          |
| `bp calls bots invite`         |                       | `<chat> <bot>`, `--project`   | Invites the bot of an integration to it                  |
| `bp calls bots remove`         | `bp calls bots rm`    | `<chat> [bot]`                | Takes it out, or its invitation back                     |
| `bp calls backgrounds list`    | `bp calls bg ls`      |                               | My backgrounds and the shared ones                       |
| `bp calls backgrounds add`     | `bp calls bg add`     | `<path>...`, `--shared`       | Uploads images as backgrounds                            |
| `bp calls backgrounds delete`  | `bp calls bg rm`      | `<background>...`             | Deletes them with their files, once confirmed            |
| `bp calls backgrounds share`   | `bp calls bg share`   | `<background>...`             | Shows them to the whole workspace                        |
| `bp calls backgrounds unshare` | `bp calls bg unshare` | `<background>...`             | Keeps them to who added them again                       |

- **People** show once each, whatever their devices. In JSON, `started_by_name` and the `name` of each participant are filled in.
- **Guests** come from outside the workspace: only who started a call of a public channel manages them, 5 at most. `--call` names another call than the one going on, by its id. All the guests or backgrounds named are found before the first one is changed.
- **Bots** listen to the people who accept, asked in the apps. `current` names those of the call, and what each is doing. The subcommands are those of [`callbots`](../../callbots/README.md), shared with `bp events call bots`.
- **A background** is named by the name of its file, or its id: a JPEG, PNG or WebP of 10 MB at most, 5 a person, 3 of them shared. Its file is deleted when the server refuses it.

## Dependencies

[`app`](../../app/README.md), [`blocks`](../../blocks/README.md), [`callbots`](../../callbots/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`upload`](../../upload/README.md).
