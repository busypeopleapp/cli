# e2ee

`bp e2ee` (`bp enc`): this machine as a device of the user's end-to-end encryption identity, which reads the private chats; the user's other devices, the backup of the keys, and the people whose identity was verified.

## Usage

```go
commands := []app.CommandFunc{e2ee.Command}
```

```sh
bp e2ee status
bp e2ee setup                 # my first device, and the key backup
bp e2ee link                  # another device: shows a code, waits
bp e2ee approve <code>        # on a device there is, for bp or the apps
bp e2ee restore               # without another device, from the backup
bp e2ee verify zoe@example.org
printf %s "$MASTER" | bp e2ee restore --stdin --name ci
```

| Command                       | Alias               | Arguments and flags                   | Does                                                                                                 |
|-------------------------------|---------------------|---------------------------------------|------------------------------------------------------------------------------------------------------|
| `bp e2ee status`              | `bp e2ee st`        |                                       | This machine, the identity and its devices, the backup, the verifications, what the workspace allows |
| `bp e2ee setup`               |                     | `--name`, `--stdin`, `--no-backup`    | Makes the identity, this machine its first device, then the backup: prints the recovery key          |
| `bp e2ee link`                |                     | `--name`                              | Shows a code (text and QR) and its digits, waits for the approval, 10 minutes at most                |
| `bp e2ee approve`             |                     | `<code>`                              | Sends the identity, and the key of the backup, to the device that shows the code, once confirmed     |
| `bp e2ee restore`             |                     | `--recovery-key`, `--stdin`, `--name` | Makes this machine a device from the backup; on a device, only opens the backup                      |
| `bp e2ee devices list`        | `bp e2ee dev ls`    |                                       | The devices, those not signed by the identity marked                                                 |
| `bp e2ee devices remove`      | `bp e2ee dev rm`    | `<device>`                            | Removes a device, by its name or id, once confirmed                                                  |
| `bp e2ee backup status`       | `bp e2ee backup st` |                                       | The backup, and whether this machine keeps it up to date                                             |
| `bp e2ee backup setup`        |                     | `--stdin`                             | Makes it: prints the recovery key                                                                    |
| `bp e2ee backup password`     |                     | `--stdin`                             | Changes the master password                                                                          |
| `bp e2ee backup recovery-key` |                     | `--stdin`                             | Replaces the recovery key: reads the whole backup, then sends it again                               |
| `bp e2ee backup remove`       | `bp e2ee backup rm` |                                       | Deletes it, once confirmed                                                                           |
| `bp e2ee verify`              |                     | `<member>`, `--code`                  | Shows the safety code, then marks the member verified                                                |
| `bp e2ee unverify`            |                     | `<member>`                            | Takes it back                                                                                        |
| `bp e2ee verifications`       | `bp e2ee ver`       |                                       | The people verified, those whose identity changed marked                                             |
| `bp e2ee sync`                |                     |                                       | Brings the private chats up to date (joins, lets devices in), gives the server key packages when few are left, and the backup what it lacks |
| `bp e2ee lock`, `unlock`      |                     |                                       | Without a keychain: forgets the passphrase of the keys, or asks for it once per login session        |
| `bp e2ee reset`               |                     | `--name`                              | A new identity, this machine its only device, once confirmed                                         |

- **Secrets** are asked for in the interactive mode, else read from stdin with `--stdin`: never an argument, which other programs of the machine could see. The master password is checked here, against the policy of the user's workspaces and the most common passwords: it never goes to the server. The recovery key is alone on stdout.
- **Safety codes** are only marked verified by somebody who compared them: in the interactive mode bp always asks, `--yes` or not; a script gives the code the other person sees with `--code`.
- **Approving** a device gives it the private chats. `--yes` skips the question, not the check that the server shows the key of the code.
- **This machine's keys** are in the encrypted store of [`e2ee`](../../e2ee/README.md), made by what makes it a device. `status` and `devices` never ask for a passphrase: a store that is locked shows as such.
- **A new recovery key** is refused when a workspace doesn't let its private chats be restored: their part of the backup would be lost.
- **After a reset**, the backup still holds the former identity: `restore` then `sync` adds the new one.

## Dependencies

[`app`](../../app/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md), [`e2ee`](../../e2ee/README.md), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`private`](../../private/README.md), [`refs`](../../refs/README.md), [`richtext`](../../richtext/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md).
