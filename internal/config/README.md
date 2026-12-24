# config

Finds bp's config folder and reads and writes its preferences, `config.toml`.

## Usage

```go
dir, err := config.Dir(flagValue, os.Getenv)
cache, err := config.CacheDir(os.Getenv)  // completion values (internal/complete)
cfg, err := config.Load(dir)  // a missing file is an empty Config
cfg.Editor = "vim"
err = config.Save(dir, cfg)   // 0700 folder, 0600 file, atomic replace

k, ok := config.FindKey("theme")  // the keys bp config sets: Keys()
err = k.Set(cfg, "dark")          // ErrInvalidValue outside k.Values
```

`Load` checks the value of every key: one a key doesn't take (`theme = "blue"`) is `ErrInvalidValue`.

## Configuration

The folder is the first of:

| Source                       | Folder                        |
|------------------------------|-------------------------------|
| `--config-dir`               | that folder                   |
| `BP_CONFIG_DIR`              | that folder                   |
| Windows                      | `%AppData%\busypeople`        |
| `XDG_CONFIG_HOME` (absolute) | `$XDG_CONFIG_HOME/busypeople` |
| otherwise (Linux, macOS)     | `~/.config/busypeople`        |

It holds:

| File              | Holds                                                                                                |
|-------------------|------------------------------------------------------------------------------------------------------|
| `config.toml`     | Preferences: `editor`, `pager`, `output`, `theme`, `images`, `default-project`, `device-name`, `aliases`            |
| `workspaces.toml` | The workspaces signed in to, and the current one (`internal/session`)                                |
| `tokens/`         | Session tokens by host, 0600, only when the OS has no keychain (`internal/session`)                  |
| `e2ee/`           | The end-to-end encryption secrets of this machine, encrypted, by instance and user (`internal/e2ee`) |

The cache folder (`CacheDir`) is the first of:

| Source                      | Folder                            |
|-----------------------------|-----------------------------------|
| `BP_CACHE_DIR`              | that folder                       |
| Windows                     | `%LocalAppData%\busypeople\cache` |
| `XDG_CACHE_HOME` (absolute) | `$XDG_CACHE_HOME/busypeople`      |
| otherwise (Linux, macOS)    | `~/.cache/busypeople`             |

It holds `completion/`: the values `internal/complete` caches, one folder per workspace.
