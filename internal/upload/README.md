# upload

Sends files of this computer, or stdin, to the workspace: for its files (`bp files upload`), or for a message (`bp messages send --attach`).

## Usage

```go
locals, clean, err := upload.Read(ctx, st, paths, "")
defer clean()
// ...
for _, l := range locals {
	f, err := upload.Send(ctx, st, ws, r, l, &chat, loc.Get("Uploading %s", l.Name))
}
```

| Function / type     | Does                                                                                                                                           |
|---------------------|------------------------------------------------------------------------------------------------------------------------------------------------|
| `Read`              | Checks every path before anything is sent, and reads their name, size and media type; `-` is stdin, copied to a temporary file `clean` removes |
| `Local`             | A file read; `Background` makes it a background of calls, `Sealed` is its encrypted content for a private chat, sent without its name nor type |
| `Send`              | Registers a file (`POST /files`), for a chat or for the workspace, then sends its content with its progress; deleted when that fails           |
| `Discard`           | Deletes files uploaded for nothing                                                                                                             |
| `Body`, `MaxAvatar` | Makes a picture the body of a request; the most bytes of a profile picture                                                                     |
| `Picture`           | Reads a small picture of a path, or stdin (`-`), refused over the size given (my picture, a custom emoji)                                      |
| `Error`             | The error of a transfer: what to do when it stalled, the API's own otherwise                                                                   |

The media type is that of the extension, else what the first bytes look like. The session is one for transfers (`app.State.TransferSession`): `--timeout` then bounds how long nothing moves.

## Dependencies

[`app`](../app/README.md), [`exitcode`](../exitcode/README.md), [`private`](../private/README.md), [`refs`](../refs/README.md), [`richtext`](../richtext/README.md), [`session`](../session/README.md).
