# locales

Gettext catalogs of bp, embedded at compile time (`locales.Data`) and loaded by [`i18n`](../internal/i18n/README.md).

```
locales/
├── locales.go      # embed.FS exposing all files
├── default.pot     # template, written by go tool xgettext
├── en_US/
│   └── default.po  # source locale: empty entries mean the source text
└── fr_FR/
    └── default.po  # French
```

## Workflow

```sh
make i18n-update   # extract the strings (xgettext) and merge them into each .po (locales-update)
make i18n-check    # fails when the catalogs are out of date or a French entry is empty
```

Then fill the new `msgstr` of `fr_FR/default.po` (see the `i18n` skill). Needs GNU gettext.
