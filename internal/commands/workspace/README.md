# workspace

`bp workspace` (`bp wsp`): the workspace itself, for its admins: its name, settings, working hours, email domains, identity providers, custom emoji, what it allows of its private chats, and its pages to read first. Its members can read some of it; the server refuses the rest.

## Usage

```go
commands := []app.CommandFunc{workspace.Command}
```

```sh
bp wsp show
bp wsp settings set calls.quality high
bp wsp work-hours set --day mon-fri=09:00-12:00,14:00-18:00 --day sat=off
bp wsp activity --since 7d --kind task
bp wsp domains add example.com
bp wsp idp add --kind oidc --file idp.jsonc
bp wsp emoji add party party.png
bp --yes wsp encryption set --private-chats off
```

| Command                                                    | Alias         | Arguments and flags                                                     | Does                                                                                                                   |
|------------------------------------------------------------|---------------|-------------------------------------------------------------------------|------------------------------------------------------------------------------------------------------------------------|
| `bp workspace show`                                        |               |                                                                         | The workspace, and for its admins its plan: what is used, what is left out                                             |
| `bp workspace update`                                      |               | `--name`, `--description`                                               | Changes them; asks for them in the interactive mode without any                                                        |
| `bp workspace settings list`                               | `settings ls` | `--category`, `--changed`                                               | The settings, their values and defaults                                                                                |
| `bp workspace settings get`                                |               | `<setting>`                                                             | One setting and what it takes; its value alone in plain mode                                                           |
| `bp workspace settings set`                                |               | `<setting> [value]`, `--default`                                        | Changes it, or gives it back its default                                                                               |
| `bp workspace work-hours get`                              | `hours get`   |                                                                         | The hours of each day, the time zone, what is refused outside, who is exempt                                           |
| `bp workspace work-hours set`                              | `hours set`   | `--day`, `--timezone` (`--tz`), `--add-exempt`, `--rm-exempt`           | Changes only what is given                                                                                             |
| `bp workspace activity`                                    | `act`         | `--since`, `--kind`, `--limit/-L`, `--all`                              | What changed in the workspace, newest first                                                                            |
| `bp workspace domains list`                                | `domains ls`  |                                                                         | The email domains, and the DNS record that proves each                                                                 |
| `bp workspace domains add` / `verify` / `delete`           | `rm`          | `<domain>`                                                              | Adds one, looks for its DNS record, removes it                                                                         |
| `bp workspace idp list` / `show`                           | `idp ls`      | `<idp>` for `show`                                                      | The identity providers; the configuration of one, and the URLs to register there                                       |
| `bp workspace idp add`                                     |               | `--kind`, `--name`, `--enabled on\|off`, `--file/-F`                    | Adds one, from the editor or a file                                                                                    |
| `bp workspace idp update`                                  |               | `<idp>`, `--name`, `--enabled on\|off`, `--file/-F`                     | Changes one                                                                                                            |
| `bp workspace idp test`                                    |               | `<idp>`, `--email`                                                      | Whether the server reaches an LDAP directory, and finds a user there                                                   |
| `bp workspace idp delete`                                  | `idp rm`      | `<idp>`                                                                 | Removes one                                                                                                            |
| `bp workspace emoji list`                                  | `emoji ls`    |                                                                         | The custom emoji                                                                                                       |
| `bp workspace emoji add`                                   |               | `<shortcode> <file>`                                                    | Adds one; `-` reads the picture from stdin                                                                             |
| `bp workspace emoji delete`                                | `emoji rm`    | `<shortcode>`                                                           | Deletes one                                                                                                            |
| `bp workspace encryption get`                              | `enc get`     |                                                                         | Whether there are private chats, whether they are restored from the key backup, how strong its master password must be |
| `bp workspace encryption set`                              | `enc set`     | `--private-chats on\|off`, `--recovery on\|off`, `--min-entropy <bits>` | Changes those given; asks for them in the interactive mode without any                                                 |
| `bp workspace read-first list` / `pin` / `unpin` / `order` | `rf`          | `[page...]`, `--group`, `--project/-p`, `--all`                         | The same command as [`bp docs read-first`](../docs/README.md)                                                          |

- **`update`:** the address of the workspace is changed by the admins of the instance, not here.
- **`settings`:** sorted by key. In the interactive mode, `ls` is a view: Enter changes the setting selected (a choice, or its value to edit), `d` gives it back its default. Keys, categories and values are completed. A switch takes `on` and `off`; bp checks numbers and choices before sending, the server the rest. An empty value is one (`settings set auth.allowed_email_domains ""`).
- **What asks first** (`--yes` in scripts): turning private chats off (`chats.private.enabled`, or `encryption set --private-chats off`), after which they can't be used until they are on again, though nothing is deleted; allowed email domains that shut members out, counted first with a `dry_run`; turning off or removing an identity provider; removing a domain; deleting an emoji.
- **`work-hours set`:** a day (`mon`), or several (`mon-fri`), with its hours or `off`. The time zone is the setting `workspace.time_zone`.
- **`activity --kind`:** a kind (`page.published`) or its first word (`page`), picked by bp among the events the server sends: the API has no filter.
- **`idp`:** the configuration has secrets, so it is never given as flags. In the interactive mode the editor opens on a commented template made from the API's own schema, and again on what is wrong until it can be sent. The flags given with `--file` replace what it says. The API doesn't give secrets back: an update says which ones aren't shown, sends only what changed, and refuses to lose a private certificate (`ca_cert`) or whole metadata (`metadata_xml`) without a word.
- **`emoji`:** `ls` draws the pictures in the interactive mode, their file ids in the others and with `--no-images`. A square picture up to 256 KB. A deleted shortcode can never be used again.
- **`encryption`:** the settings `chats.private.enabled`, `chats.private.recovery_enabled` and `chats.private.master_password_min_entropy_bits`, read by [`private`](../../private/README.md) as in `bp e2ee status`. The server has the highest value `--min-entropy` takes.

## Dependencies

[`apicmd`](../../apicmd/README.md), [`app`](../../app/README.md), [`blocks`](../../blocks/README.md), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md), [`docs`](../docs/README.md), [`editor`](../../editor/README.md), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`private`](../../private/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), [`upload`](../../upload/README.md), [`when`](../../when/README.md), the server's `pkg/api`.
