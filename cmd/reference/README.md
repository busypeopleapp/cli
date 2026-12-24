# reference

Documents the commands of bp from its command tree, in English: the Markdown pages of [`docs/reference`](../../docs/reference/README.md), and the man pages the archives and packages hold.

## Usage

```bash
make reference   # docs/reference; make generate runs it too
go run ./cmd/reference -man man -version v1.2.3 -date 2026-12-24
```

| Flag        | Does                                                                   |
|-------------|------------------------------------------------------------------------|
| `-markdown` | The folder of the Markdown pages                                       |
| `-man`      | The folder of the man pages, compressed: `bp.1.gz`, `bp-tasks.1.gz`... |
| `-version`  | The version the man pages name                                         |
| `-date`     | The date the man pages give                                            |

The pages of a folder replace the ones there, so those of a removed command go away.

- **Markdown pages** are committed, and name no version: they only change with the commands. The test of this package fails when they are out of date.
- **Man pages** are not committed: GoReleaser writes them before the builds (`packaging/goreleaser.yaml`). There is one per top-level command, which describes its subcommands.

## Dependencies

[`app`](../../internal/app/README.md) (`ReferencePages`, `ManPages`) and [`commands`](../../internal/commands/README.md).
