# download

Writes what bp downloads to this computer: under a safe name, never over a file without asking, and only once whole. For the files of the workspace (`bp files`) and the exports (`bp me export`).

## Usage

```go
path := download.Destination(out, download.SafeName(name)) // out: --output
if err := download.Replace(st, path, confirm); err != nil {
	return err
}
err := download.Save(st, download.File{Name: name, Size: size, Hash: sha256}, path, body, refused)
```

| Function / type        | Does                                                                                                                                                                                    |
|------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `SafeName`             | The name to save a file under: what would leave the folder, hide the file, trick a terminal or not fit a file name replaced, 255 bytes at most                                          |
| `Destination`, `IsDir` | Where a file goes with `--output`: the current folder, a folder, or a file                                                                                                              |
| `Replace`              | Asks before replacing what is there; plain and JSON modes need `--yes`; a folder is refused                                                                                             |
| `Save`, `File`         | Writes to a temporary file of the same folder, its progress shown, checks its SHA-256 when it is known, then renames it: a transfer that fails leaves nothing, and what was there stays |

## Dependencies

[`app`](../app/README.md).
