# bp alias

Manage your shortcuts of bp commands

```sh
bp alias [command [command options]]
```

An alias stands for the start of a command: with bp alias set mine "tasks ls --assignee me", bp mine runs bp tasks ls --assignee me, followed by the words typed after mine. An alias can't have the name of a command, and its expansion is not expanded again.

## bp alias set

Create or change an alias

```sh
bp alias set <name> <expansion>
```

## bp alias list (ls)

List the aliases

```sh
bp alias list
```

## bp alias rm (remove)

Remove an alias

```sh
bp alias rm <name>
```

[All the commands and the global flags](README.md)
