# bp licences (licenses)

The packages BusyPeople is made with, and their licenses

```sh
bp licences [options]
```

Lists the third-party packages bp and the server of the workspace ship. A package both ship is there once, unless its version, its license or its text differs. The server is the one of the current workspace, or of --workspace, even when its session ended; when its list can't be read, bp's own packages are still listed. Without any sign-in, only those are, and no request is made. --json gives the full texts too. In interactive mode, without --cli, --server or --name, it opens a view that searches as you type, where Enter shows a package with the text of its license.

**Flags**

| Flag | Does |
|---|---|
| `--cli` | only the packages bp ships, read without any request |
| `--server` | only the packages the server of the workspace ships |
| `--name <text>` | only the packages whose name contains this text |

[All the commands and the global flags](README.md)
