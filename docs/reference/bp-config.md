# bp config (cfg)

Read and change the preferences of config.toml

```sh
bp config [command [command options]]
```

## bp config list (ls)

List the preferences and their values

```sh
bp config list
```

## bp config get

Print a preference's value, empty for the default

```sh
bp config get <key>
```

## bp config set

Set a preference

```sh
bp config set <key> <value>
```

## bp config unset

Set a preference back to its default

```sh
bp config unset <key>
```

## bp config path

Print the config folder

```sh
bp config path
```

## bp config edit

Open config.toml in the editor

```sh
bp config edit
```

Opens config.toml in the editor: the editor preference, else $VISUAL, else $EDITOR, else vi (notepad on Windows). The file is created when there is none. bp tells what is wrong in it once the editor quits.

[All the commands and the global flags](README.md)
