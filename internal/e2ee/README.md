# e2ee

This machine as a device of the user's end-to-end encryption identity, on top of the server's [`pkg/e2ee`](https://pkg.go.dev/busypeople.tech/server/pkg/e2ee). It has three layers: the **device** (identity, linking, key backup, safety codes), the **groups** of the private chats, with their messages and files, and the **encrypted store** of what it keeps secret: its keys, the groups of the private chats, the keys of their messages.

## Usage

```go
at := e2ee.Location{ConfigDir: dir, RuntimeDir: xdgRuntimeDir, Keyring: session.OSKeyring(), Instance: "api.example.com", User: userID}
s, err := at.Open(ctx, askPassphrase) // made the first time
err = s.Exclusive(ctx, func() error { // read, change, save: one bp at a time
	if err := s.Load("group", &group); err != nil {
		return err
	}
	return s.Save("group", next(group))
})
```

Commands open it with `app.State.E2EEStore`, which asks for the passphrase and says what to do about errors.

```go
d := &e2ee.Device{Client: client, Store: s, User: userID}
err = d.SetUp(ctx, "laptop")                    // the first device
recovery, err := d.SetUpBackup(ctx, password)   // shown once
link, err := d.StartLink(ctx)                   // or, on another machine
err = link.Wait(ctx, "desk", e2ee.LinkPoll)
```

| Function / type                                                                    | Does                                                                                                                      |
|------------------------------------------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------|
| `Device.State`                                                                     | Where this machine stands: `NoIdentity`, `Elsewhere`, `Revoked` (it has the identity's key, and is not a device), `Ready` |
| `Device.SetUp`, `Reset`                                                            | Makes the identity, or a new one, this machine its first device; `SetUp` registers a revoked one again                    |
| `Device.StartLink`, `Link.Wait`                                                    | Asks to be a device, and waits for the answer                                                                             |
| `Device.ReadLink`, `LinkRequest.Approve`                                           | Reads the code of a device that asks, and sends it the identity                                                           |
| `Device.Restore`, `OpenBackup`                                                     | Makes this machine a device from the backup, or only opens it on a device                                                 |
| `Device.SetUpBackup`, `ChangePassword`, `NewRecoveryKey`, `RemoveBackup`, `BackUp` | The key backup; `BackUp` sends it what it lacks                                                                           |
| `Device.CheckPassword`, `EntropyBits`                                              | Whether a master password meets the policy, told without the server                                                       |
| `Device.Peer`, `Verify`, `Peer.Lines`, `Peer.Same`                                 | The safety code with somebody, and marking them verified                                                                  |
| `Device.TopUp`, `Revoke`, `Trusted`                                                | Key packages, removing a device, telling a device the identity signed                                                     |

Errors of the API come back as they are; the others are the `Err...` of the package, which the commands explain.

| Function / type                                     | Does                                                                                                                                                          |
|-----------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Location`                                          | Where the store of a user on an instance is, and what may hold its key                                                                                        |
| `Location.Open`                                     | Opens the store, or makes it; `AskFunc` asks for the passphrase, or to choose one                                                                             |
| `Location.Protection`                               | `Keychain`, `Passphrase`, or `NoStore`                                                                                                                        |
| `Store.Unlock`, `Location.Lock`                     | Without a keychain: keeps the key until the end of the login session, or forgets it; `Location.Unlocked` tells whether it is                                  |
| `Location.Destroy`                                  | Deletes the store and its key                                                                                                                                 |
| `Groups.Sync`, `SyncAll`                            | Brings the group of a chat, or of those that changed, up to date: joins, follows, lets in and takes out devices; `Sync` starts it when it is this device's to |
| `Groups.Seal`, `Chat`, `Chat.Open`, `Behind`        | Encrypts a message; what is kept of a chat, which opens its messages; whether a newer key is needed                                                           |
| `SealFile`, `File.Open`, `Groups.KeepFiles`, `File` | Encrypts a file with a key of its own; decrypts it; keeps the keys of files, found by id                                                                      |
| `Store.Load`, `Save`, `Remove`                      | A record by its name, as JSON; `ErrNoRecord`                                                                                                                  |
| `Store.Exclusive`                                   | Runs a change while no other bp runs one: whatever reads a record to save it changed goes through it. It doesn't nest                                         |

## What the server can't do

- **Pass another identity for the user's:** the key received by a link or read in the backup must be the one the server shows, else nothing is registered.
- **Slip a device in:** `Trusted` checks that the identity signed it.
- **Get the identity through a link:** it is sealed to the key in the code, compared with the server's.
- **See the master password:** it is checked here, `commonpasswords/list.txt` included (from [SecLists](https://github.com/danielmiessler/SecLists), MIT, at the commit in `commonpasswords/VERSION`: those of 8 characters and more among the 10,000 most common).

Keys are kept before the server knows them (the identity's, those of the key packages), so that a bp stopped halfway loses nothing: `SetUp` goes on where it was.

## The groups

Each private chat has an MLS group of the devices of its members; each change of it (a commit) starts an epoch, with a key its messages are encrypted with. A restarted group begins a new generation.

- **Started** by the device of the chat's creator that opened it, or, after a restart, by whichever comes first.
- **Kept in step** with the members' devices: compared only when the server's digest of them changed, or another device changed the group (it may have taken out a device it did not know yet). Only devices signed by their identity get in, with a key package that is theirs. An identity that can't be read is an error, never "no device": it would take somebody out.
- **Conflicts:** another device's change first, bp catches up and tries again (3 times). A change is kept before it is sent, so one whose answer was lost is known as this machine's own later.
- **Welcomes** are only taken for the chat they were made for. `ErrWaiting`: no device let this one in yet.
- **Messages** open only when a device of their author, in the group at that epoch, signed them (`ErrUnreadable` otherwise, `ErrNoReadKey` without the key).

## How it is protected

- **The key** of a store is random (32 bytes), made with it. It is kept:
  - **in the OS keychain** (service `busypeople`, account `e2ee:<API host>:<user id>:<store id>`: two config folders never share a key), when there is one that works;
  - **else encrypted with a passphrase** of 12 characters at least, through argon2id (64 MiB, 3 passes, 4 lanes), in `key.json`. bp never falls back to an unprotected file, as it does for session tokens.
- **Records** are encrypted with AES-256-GCM, each bound to its name, its user and its instance: a file changed, or put in the place of another, is refused (`ErrDamaged`). File names are keyed hashes, since names hold the ids of chats.
- **A keychain that fails** never makes a new store: `ErrKeychain` when it doesn't answer, `ErrKeyLost` when it no longer has the key.
- **Unlocked key:** `Unlock` writes it in `$XDG_RUNTIME_DIR`, private to the user, in memory and emptied at sign-out. Without that folder it is refused (`ErrNoRuntimeDir`), rather than leaving the key on the disk.

What it doesn't protect against: a program running as the user, which can ask the keychain too, and an older copy of the files put back in place of the current ones.

Records: `device` (the identity's key, the device's, its key packages), `identity:pending` (an identity being made), `backup` (its key, and what it holds), `chats`, `chat:<id>` (the group and read keys of each private chat) and `file:<id>` (the key, name and type of a file).

## Files

In `e2ee/<API host>/<user id>/` of the config folder, files 0600 and folders 0700; the `:` of a port becomes `_`.

| File             | Holds                                                            |
|------------------|------------------------------------------------------------------|
| `key.json`       | What protects the key, and, with a passphrase, the key encrypted |
| `records/<hash>` | A record: a version byte, a nonce, the content encrypted         |
| `lock`           | Locked by `Exclusive`, which every system frees when a bp stops  |

A write goes to the disk before it replaces the file: a bp stopped halfway leaves the record before.

## Dependencies

[`config`](../config/README.md) (folder name), [`session`](../session/README.md) (`Keyring`), the server's `pkg/e2ee` (everything cryptographic: the formats are the apps') and `pkg/api`, [gofrs/flock](https://github.com/gofrs/flock) (the lock between processes), `google/uuid`.
