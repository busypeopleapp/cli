# licences

Lists the third-party packages bp ships, with the texts of their licenses, for [`bp licences`](../../internal/commands/licences/README.md). The server has [the same tool](https://github.com/busypeopleapp/server) for its own list.

## Usage

```bash
make licences-generate   # writes internal/licences/licences.gen.go (part of make generate)
make license-check       # fails when a license is not accepted, or a text is missing (part of make lint)
make licenses            # the license files the archives and packages hold
```

| Flag             | Does                                                                                                              |
|------------------|-------------------------------------------------------------------------------------------------------------------|
| `-o <file>`      | Writes the list to a Go file of [`internal/licences`](../../internal/licences/README.md)                          |
| `-check`         | Only checks the list                                                                                              |
| `-allowed <ids>` | With `-check`, the only licenses accepted, comma-separated: `ALLOWED_LICENSES` of the Makefile                    |
| `-unclassified`  | Prints the modules `go-licenses save` must ignore                                                                 |
| `-save <dir>`    | Copies to a folder the license files `go-licenses save` leaves out: those of the ignored modules, and the assets' |

It runs from anywhere in the repository, and takes about a second.

## What is listed

- **Go modules** compiled into `cmd/bp`, for every platform of [`packaging/goreleaser.yaml`](../../packaging/goreleaser.yaml): some are only used on one. Their license and `NOTICE` files are found and recognized with the library of `go-licenses`. Our own modules (`busypeople.tech/`) are left out.
- **The Go standard library**, in the version that builds bp.
- **Embedded assets** that are no Go module: the common passwords of SecLists, whose version is `internal/e2ee/commonpasswords/VERSION`. Nothing detects one missing: add each new one to `Assets` (`reviewed.go`).

The text of an MPL-2.0 package always ends with where to get its source.

## Special cases

They are all in `reviewed.go`, for `make licenses` too:

- **`unclassifiedModules`**: `go-licenses` recognizes the font license of chroma (OFL-1.1), but `go-licenses save` refuses it.
- **`replacedModules`**: a module `go.mod` replaces by a modified copy. What changed is read from the first column of the table of changes of the copy's README, whose header must be `Change`.

## Checks

It fails, naming every package at fault, when one has no version, no license text or a license that isn't recognized, is listed twice, or is replaced in `go.mod` without an entry in `replacedModules`; and when an entry there is no longer replaced.

## Dependencies

[`licences`](../../internal/licences/README.md); `google/go-licenses`, `golang.org/x/mod`, `golang.org/x/sync`, `go.yaml.in/yaml`.
