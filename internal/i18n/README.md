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

| Function / type                                       | Does                                                                                                           |
|-------------------------------------------------------|----------------------------------------------------------------------------------------------------------------|
| `Locale`                                              | `Get`, `GetC`, `GetN`, `GetCN`, `GetD`, `Errorf`, `ErrorfC`, `ErrorfN`                                         |
| `Load`                                                | The locale of a code, from `<code>/<domain>.po` files                                                          |
| `Resolve`                                             | The supported locale from `--lang`, `LC_ALL`, `LC_MESSAGES`, `LANG`                                            |
| `Supported`                                           | `en_US` (the source) and `fr_FR`                                                                               |
| `Day`, `Clock`, `Moment`, `ExactClock`, `ExactMoment` | A date and a time, short: `Dec 31, 2026 5:30 PM`, `31/12/2026 17:30`; the exact ones with the seconds          |
| `Date`, `DateTime`                                    | The same in words, for the details of one thing: jeudi 31 décembre 2026 à 17:30                                |
| `MonthYear`, `Month`                                  | A month, with its year or alone                                                                                |
| `ISODay`, `ISOClock`                                  | `Day` and `Clock` of the texts the API gives (2026-12-31, 17:30)                                               |
| `ParseMoment`                                         | The date a text starts with, for tables to sort by                                                             |
| `Locale.LocalDates`                                   | Whether all of these follow the locale, as `app` sets it in interactive mode; ISO dates otherwise, for scripts |
| `POFileForDomain`                                     | A domain's catalog file name (`default` → `default.po`)                                                        |

## Configuration

| Source                          | Example       |
|---------------------------------|---------------|
| `--lang`                        | `fr`, `fr_FR` |
| `LC_ALL`, `LC_MESSAGES`, `LANG` | `fr_FR.UTF-8` |

`C`, `POSIX` and unsupported languages give English.
