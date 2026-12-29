# bp integrations (int)

List the integrations of the workspace, add and manage them

```sh
bp integrations [command [command options]]
```

For the admins of the workspace. An integration is named by its name, its handle (@acme) or its id. It is a bot, member of the workspace, which reads and writes only what its scopes allow and what it can see.

## bp integrations list (ls)

List the integrations, the first added first

```sh
bp integrations list
```

In the interactive mode, a view: Enter or o shows an integration, n adds one, s opens its setup, w its own settings, a approves its update, l lists its webhook deliveries, c its calls, r resumes its webhook, d removes it.

## bp integrations show

Show an integration: what it is, what it may do, and how it fares

```sh
bp integrations show <integration>
```

## bp integrations preview

Show what an integration is and asks for, without adding it

```sh
bp integrations preview <manifest URL>
```

## bp integrations add

Add an integration to the workspace, by the URL of its manifest

```sh
bp integrations add [options] <manifest URL>
```

Shows what it asks for first, and adds it once you agree: its bot joins the workspace, and the browser opens on the site of the integration to finish its setup, within 5 minutes (bp int setup opens it again). An integration removed comes back with the same bot.

**Flags**

| Flag | Does |
|---|---|
| `--digest <digest>` | adds it only if its manifest is still the one of this digest, which bp int preview shows |
| `--no-browser` | prints the link of the setup instead of opening it |

## bp integrations setup

Finish the setup of an integration, or run it again

```sh
bp integrations setup [options] <integration>
```

Opens the browser on the site of the integration, with a code that works once, for 5 minutes. A setup run again replaces its secret.

**Flags**

| Flag | Does |
|---|---|
| `--no-browser` | prints the link of the setup instead of opening it |

## bp integrations settings

Open an integration's own settings, on its site

```sh
bp integrations settings [options] <integration>
```

Opens the browser with a code that tells the integration who you are, which works once, for 5 minutes. Its secret and its access stay as they are.

**Flags**

| Flag | Does |
|---|---|
| `--no-browser` | prints the link of the settings instead of opening it |

## bp integrations approve

Approve the update of an integration, which asks for more

```sh
bp integrations approve <integration>
```

Shows the scopes and the events it adds first. Until then, the integration works as it was approved.

## bp integrations remove (rm)

Remove integrations from the workspace

```sh
bp integrations remove <integration>...
```

They stop working at once and their bots leave; what the bots wrote stays. Adding the manifest again brings both back.

## bp integrations secret

Replace the secret of an integration

```sh
bp integrations secret [command [command options]]
```

## bp integrations secret rotate

Drop the secret and tokens of an integration, and set it up again

```sh
bp integrations secret rotate [options] <integration>
```

For a secret that leaked: the integration stops at once, until its setup, which opens in the browser, is finished.

**Flags**

| Flag | Does |
|---|---|
| `--no-browser` | prints the link of the setup instead of opening it |

## bp integrations webhook

Resume the webhook of an integration

```sh
bp integrations webhook [command [command options]]
```

## bp integrations webhook resume

Resume the webhook of an integration, paused after failing for a day

```sh
bp integrations webhook resume <integration>
```

The events waiting are sent again right away. bp int deliveries --failed shows why it failed.

## bp integrations deliveries

List what the webhook of an integration was sent, the last event first

```sh
bp integrations deliveries [options] <integration>
```

Kept 7 days. The answer is the HTTP status of its server, or why it couldn't be reached.

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--failed` | only those dropped, or whose last attempt failed |

## bp integrations calls

List the API calls of an integration, the last first

```sh
bp integrations calls [options] <integration>
```

The route, the scope it needs, the answer and what it was about; never what was sent or answered.

**Flags**

| Flag | Does |
|---|---|
| `--limit, -L <number>` | shows at most this number of items (default: 30) |
| `--all` | shows every item, fetching all the pages |
| `--failed` | only those refused or failed |

## bp integrations scopes

List the scopes integrations can ask for

```sh
bp integrations scopes
```

For those who write a manifest. A write scope includes the read one.

[All the commands and the global flags](README.md)
