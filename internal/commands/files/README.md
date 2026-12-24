# files

`bp files` (`bp f`): the files of the workspace, those uploaded to it and those its pages show. List them, show one with its picture, upload, download and delete them. The files of a chat go with its messages (`bp msg send --attach`): `--chat` lists them.

## Usage

```go
commands := []app.CommandFunc{files.Command}
```

```sh
bp f                                      # the latest files; a view in a terminal
bp f ls --type image --name logo
bp f ls --page Specs/roadmap              # the files a page shows
bp f show photo.png                       # details, and the picture
bp f show report.pdf --open               # in its app on this computer
bp f up *.png --page Specs/roadmap        # shown at the end of the page
id=$(bp f up report.pdf -q)
echo test | bp f up --page Specs/roadmap  # stdin, as stdin.txt
pg_dump shop | gzip | bp f up --name shop.sql.gz
bp f dl report.pdf -o ~/Downloads
bp f dl photo.png --variant thumbnail --width 400 -o -
bp f rm old.zip
```

| Command         | Alias     | Arguments and flags                                                                                       | Does                                     |
|-----------------|-----------|-----------------------------------------------------------------------------------------------------------|------------------------------------------|
| `bp files list` | `bp f ls` | `--name`, `--type/-t`, `--page`, `--chat`, `--pending`, `--limit/-L`, `--all`, `--sort created`, `--desc` | The files, the latest first              |
| `bp f show`     |           | `<file>`, `--open/-o`                                                                                     | Details, with a preview of a picture     |
| `bp f upload`   | `bp f up` | `[path...]`, `--page`, `--name`                                                                           | Uploads them, maybe at the end of a page |
| `bp f download` | `bp f dl` | `<file...>`, `--output/-o`, `--variant`, `--width`                                                        | Downloads them, or a rendition           |
| `bp f delete`   | `bp f rm` | `<file...>`                                                                                               | Deletes them for good                    |

- **Files** are named by id, by name (case ignored; several of the name is a usage error listing their ids), or by their link in Markdown (`refs.Resolver.File`).
- **`list`** reads `GET /files`, only the files whose content is there; `--pending` lists the others. `--type` takes `image`, `video`, `audio`, `text`, `pdf` or the start of a media type. `--page` reads the links of the page's latest version instead, in its order, each file once, those gone left out. `--chat` reads the files of the chat's latest 1000 messages, of all of them with `--all`, the latest first; not those of the replies in threads. The API tells neither who uploaded a file nor the files of a chat.
- **View:** in the interactive mode, Enter shows a file in the reader with its picture, `w` downloads it to the current folder, `o` opens it on this computer, `d` deletes it once confirmed.
- **`show --open`** downloads the file to the cache folder (`files/<id>/`, kept: a file never changes) and hands it to the OS. Only documents, pictures, sounds and videos, by extension (`openable`): the OS would run a program or a script, and anyone in the workspace may have uploaded it.
- **`upload`** without arguments, in the interactive mode, asks for the path: the names that match show under it as it is typed; Tab completes what they share, then goes from one to the next (Shift+Tab back; the arrows too), and Enter or `/` goes into the folder selected; `~` is the home folder, and a folder or a missing file is refused there. In shells, file names complete by themselves. It checks every path first, registers each file (`POST /files`), then sends its content (`PUT /files/{id}/content`). The media type is the extension's, else what the first bytes look like. A file whose content fails, or is interrupted, is deleted. After a failure the files already uploaded are listed, and added to the page. `--page` adds them to the latest version, read again (3 tries) when someone saves the page meanwhile.
- **Stdin:** without arguments, `upload` takes the data piped to it (a pipe or a redirected file, not a terminal nor `/dev/null`); `-` among paths is stdin too. It is first copied to a temporary file, since the server wants the size. Its name is `--name`, else `stdin` with the extension its first bytes tell (`stdin.txt`, `stdin.png`). `--name` also renames a single file.
- **`download`** writes next to the destination and renames once the whole file is there and its SHA-256 matches. A file already there is replaced only once confirmed, or with `--yes`. Names lose what would leave the folder, hide the file or trick a terminal ([`download`](../../download/README.md)).
- **Private chats:** the server only knows their files as `encrypted`. bp shows their name, type and size, and downloads them decrypted, on a machine that read their message: `bp f ls --chat` does.
- **Timeout:** `--timeout` bounds how long nothing moves, not the whole transfer (`app.State.TransferSession`).

## Dependencies

[`app`](../../app/README.md), [`blocks`](../../blocks/README.md) (sizes), [`complete`](../../complete/README.md), [`config`](../../config/README.md) (cache folder), [`download`](../../download/README.md), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`richtext`](../../richtext/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), [`upload`](../../upload/README.md).
