# i18n

Translates bp's messages with the gettext catalogs embedded by [`locales`](../../locales/README.md), through [gotext](https://github.com/leonelquinteros/gotext).

## Usage

```go
loc, err := i18n.Load(locales.Data, i18n.Resolve(langFlag, os.Getenv))
loc.Get("Print the version of bp")
loc.GetN("%d task", "%d tasks", n, n)
return loc.Errorf("no workspace named %s", name)
```

Methods of `Locale` only ever receive static string literals: `go tool xgettext` extracts them into `locales/default.pot` (see the `i18n` skill).

| Function / type   | Does                                                                   |
|-------------------|------------------------------------------------------------------------|
| `Locale`          | `Get`, `GetC`, `GetN`, `GetCN`, `GetD`, `Errorf`, `ErrorfC`, `ErrorfN` |
| `Load`            | The locale of a code, from `<code>/<domain>.po` files                  |
| `Resolve`         | The supported locale from `--lang`, `LC_ALL`, `LC_MESSAGES`, `LANG`    |
| `Supported`       | `en_US` (the source) and `fr_FR`                                       |
| `POFileForDomain` | A domain's catalog file name (`default` → `default.po`)                |

## Configuration

| Source                          | Example       |
|---------------------------------|---------------|
| `--lang`                        | `fr`, `fr_FR` |
| `LC_ALL`, `LC_MESSAGES`, `LANG` | `fr_FR.UTF-8` |

`C`, `POSIX` and unsupported languages give English.
