# bp auth (a)

Sign in to workspaces and manage their sessions

```sh
bp auth [command [command options]]
```

Signs in through the browser, with any sign-in method of the workspace and its second factor. Sessions last 31 days without use. Tokens are kept in the OS keychain, or in the tokens folder of the config folder when there is none.

## bp auth workspace (ws)

Sign in to a workspace and make it current

```sh
bp auth workspace [options] <address>
```

Opens the workspace's sign-in page in the browser; bp gets the session once you signed in. The address is the workspace's, such as team.example.com. With --no-browser, open the link on any device and type the code the page shows.

**Flags**

| Flag | Does |
|---|---|
| `--no-browser` | don't open the browser: open the link on any device, then type the code it shows |
| `--alias <name>` | short name to give the workspace, for --workspace |

## bp auth instance (in)

Sign in to the administration of an instance

```sh
bp auth instance [options] <address>
```

Signs in on the instance's administration host (admin.example.com), as an instance administrator; bp admin and bp api admin use this session. Any address of the instance will do: its administration host, its domain or a workspace.

**Flags**

| Flag | Does |
|---|---|
| `--no-browser` | don't open the browser: open the link on any device, then type the code it shows |

## bp auth list (ls)

List the workspaces signed in to, the current one marked

```sh
bp auth list
```

## bp auth use (u)

Change the current workspace

```sh
bp auth use <workspace>
```

## bp auth status (st)

Show the user, workspace and session, and the server's version

```sh
bp auth status [workspace]
```

## bp auth refresh

Refresh the session now

```sh
bp auth refresh [workspace]
```

## bp auth logout (out)

Sign out: end the session on the server and forget it

```sh
bp auth logout [options] [workspace]
```

**Flags**

| Flag | Does |
|---|---|
| `--all` | sign out of every workspace and instance |

## bp auth token

Print the session's token, for scripts

```sh
bp auth token [workspace]
```

Prints the token of the session alone, for tools that call the API themselves (Authorization: Bearer). Anyone who has it acts as you: never share it.

[All the commands and the global flags](README.md)
