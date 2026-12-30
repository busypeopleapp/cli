---
name: i18n
description: Translations of bp. Covers gettext catalogs in locales/, i18n.Locale calls, xgettext extraction, make i18n-update, how the BusyPeople product name is written, and completing French translations. Use when adding or changing any user-facing or translatable string (command usages, flag usages, labels, messages, errors), when locales/*.po or *.pot files change, or when asked to update translations.
---

# i18n

## Static literals only

`i18n.Locale` methods (`Get`, `GetC`, `GetN`, `GetCN`, `GetD`, `Errorf`, ...) MUST always receive **static string literals**, never variables or constants. xgettext parses the source statically to extract translatable strings, so anything else is silently missing from the catalogs.

## Dates and times

Never write a date with `t.Format` in what bp shows. Use `i18n.Day`, `Clock`, `Moment` (`conversation.Moment` for local time) in lists and lines, and `i18n.Date`, `DateTime` in the details of one thing; `ISODay` and `ISOClock` for those the API gives as text. In interactive mode, they follow the locale (`Dec 31, 2026 5:30 PM`, `31/12/2026 17:30`); in plain mode, with `--quiet` and in JSON, they are ISO, for scripts (`Locale.LocalDates`, set by `app`). What bp sends to the API, compares, or gives to be typed again (the values of flags, forms and completions) stays ISO: format it with a layout.

## Product name

The product is written **BusyPeople** (one word, two capitals) in every mail, message, error, description and translation, in every language. Never "busypeople", "Busypeople" or "Busy People". Identifiers, domains and technical names (module paths, DB names, container names) are not user-facing and keep their lowercase form.

## Catalogs

- Catalogs live in `locales/`: `default.pot` (one domain for now) and one `.po` per locale (`en_US`, the source, and `fr_FR`), embedded in the binary (`locales.Data`).
- The locale comes from `--lang`, then `LC_ALL`, `LC_MESSAGES`, `LANG`, falling back to English (`i18n.Resolve`). The tree is built after the locale is known, so command and flag usages are translated with `loc.Get(...)` where the command is declared.
- An error the user reads is built with `loc.Errorf(...)`; plain `errors.New` and `fmt.Errorf` are not extracted (they wrap and add context).
- Messages from the server come already translated: the client sends `Accept-Language` with the locale.
- Terms: keep BusyPeople's own vocabulary, as the web app uses it (workspace, project, task, page, chat). Commands, flags and values (`--json`, `bp tasks ls`) are never translated.

## Updating

1. Run `make i18n-update` after adding or changing translatable strings. It refreshes the `.pot` files and merges them into every `.po`.
2. Fill every new or changed `msgstr` in `locales/fr_FR/*.po`. Keep French typography: a space before `:`, `;`, `?` and `!`. Keep the format verbs (`%s`, `%d`) in the same order.
3. Check that nothing is left untranslated or fuzzy:
   ```sh
   for f in locales/fr_FR/*.po; do msgfmt --statistics -o /dev/null "$f"; done
   ```
   Run `msgfmt` once per file. Passing several files at once reports false "duplicate message" errors across domains.
4. `make i18n-check` (part of `make lint`) fails when the catalogs are out of date with the code or a French entry is empty. The catalogs carry the source lines (`#: file:line`), so any edit above a string changes them: run `make i18n-update` before committing.
