# admin

`bp admin` (`bp adm`): the administration of an instance, as the web app's administration pages do it, with the session `bp auth instance` opens on its admin host (`State.AdminSession`). It acts on the instance of the current workspace, or on the one of `--workspace`, given as its admin host. The admins of a workspace manage it with [`workspace`](../workspace/README.md) and [`members`](../members/README.md).

## Usage

```go
commands := []app.CommandFunc{admin.Command}
```

```sh
bp auth instance admin.example.com
bp adm ws ls
bp adm ws create Design --plan Pro --owner ada@example.com
bp adm ws members add design bob@example.com --first-name Bob --last-name Martin
bp adm ws admins grant design bob@example.com
bp --yes adm ws update design --state read-only
bp --yes adm ws rm design
bp adm ws restore design
bp adm u ls --sort role
bp adm u create "Eve Moss <eve@example.com>" --workspace design
bp adm u names bob@example.com design --nickname bobby
bp --yes adm u update bob@example.com --disabled
bp --yes adm u sign-out bob@example.com
bp adm plans create Pro --users 50 --storage 10GB --feature all --limit message_files=5
bp adm settings set workspaces.workspaces.purge_days 60
bp adm storages create local files --root-path /var/lib/busypeople/files
bp adm storages create s3 bucket --bucket team --endpoint https://s3.example.com --access-key ID --stdin < secret.txt
bp adm providers set google --client-id ID --stdin < secret.txt
bp adm providers on google
bp adm nodes create sfu calls-2 --url wss://sfu2.example.com/ --capacity 150 > node.env
bp adm nodes drain calls-2 --wait --max-wait 2h
bp --yes adm nodes rm calls-2
bp --json adm plans show Pro | bp adm plans create Copy --file -
```

## Commands

`bp admin workspaces` (`ws`): a workspace is named by its slug, its name when no other has it, or its id; a user by their email, their id, or `me`.

| Command                         | Alias  | Arguments, flags                                                                                                        | Does                                                                       |
|---------------------------------|--------|-------------------------------------------------------------------------------------------------------------------------|----------------------------------------------------------------------------|
| `list`                          | `ls`   | `[search]` `--deleted` `--limit/-L` `--all`                                                                             | Slug, name, plan, storage, state of those in use, or of the deleted ones   |
| `show`                          |        | `<workspace>`                                                                                                           | Its details, deleted or not                                                |
| `create`                        | `add`  | `<name>` `--slug` `--description` `--plan` `--storage` `--no-storage` `--locale` `--owner` `--first-name` `--last-name` | Makes one, with `--owner` as its admin                                     |
| `update`                        | `edit` | `<workspace>` `--name` `--slug` `--description` `--plan` `--storage` `--locale` `--state`                               | Changes what is given                                                      |
| `delete`                        | `rm`   | `<workspace>...`                                                                                                        | Deletes them, after a confirmation or `--yes`                              |
| `restore`                       |        | `<workspace>...`                                                                                                        | Brings deleted ones back                                                   |
| `members list`                  | `ls`   | `<workspace>` `--limit/-L` `--all`                                                                                      | Email, role, account, date they joined                                     |
| `members add`                   |        | `<workspace> <user>` `--first-name` `--last-name`                                                                       | Adds a user, or renames a member                                           |
| `members resend`                |        | `<workspace> <user>...`                                                                                                 | Sends their invitation again to those who never chose a password           |
| `members remove`                | `rm`   | `<workspace> <user>...`                                                                                                 | Removes them, after a confirmation or `--yes`                              |
| `admins grant`, `admins revoke` |        | `<workspace> <user>...`                                                                                                 | Makes members admins, or takes it back                                     |
| `erase-member`                  |        | `<workspace> <user>` `--confirm`                                                                                        | Removes a member for good and erases their data                            |
| `export-member`                 |        | `<workspace> <user>`                                                                                                    | Starts an export of a member's data, among the administrator's own exports |

`bp admin users` (`u`): a user is named by their email, their id, or `me`; a bot, by its id.

| Command      | Alias  | Arguments, flags                                                                                                          | Does                                                                |
|--------------|--------|---------------------------------------------------------------------------------------------------------------------------|---------------------------------------------------------------------|
| `list`       | `ls`   | `[search]` `--sort` `--bots` `--limit/-L` `--all`                                                                         | Email, role, account, date of creation; the search is in the emails |
| `show`       |        | `<user>`                                                                                                                  | Their account, and their name in the instance and in each workspace |
| `create`     | `add`  | `<email>` `--workspace` `--first-name` `--last-name` `--middle-name` `--nickname` `--title` `--locale` `--instance-admin` | Creates a user in the workspaces given, and invites them            |
| `update`     | `edit` | `<user>` `--disabled` `--instance-admin` `--locale` `--timezone`                                                          | Changes what is given                                               |
| `names`      |        | `<user> [workspace]` `--first-name` `--last-name` `--middle-name` `--nickname` `--title`                                  | Changes their name in a workspace, or in the instance without one   |
| `sign-out`   |        | `<user>...`                                                                                                               | Ends all their sessions, after a confirmation or `--yes`            |
| `reset-mfa`  |        | `<user>...`                                                                                                               | Removes their second factors, after a confirmation or `--yes`       |
| `workspaces` | `ws`   | `<user>`                                                                                                                  | The workspaces they are in, their role, since when                  |

`bp admin plans`: a plan is named by its name or its id.

| Command              | Alias  | Arguments, flags                                                                                             | Does                                                                         |
|----------------------|--------|--------------------------------------------------------------------------------------------------------------|------------------------------------------------------------------------------|
| `list`               | `ls`   | `[search]` `--limit/-L` `--all`                                                                              | Name, how many workspaces have it, main limits                               |
| `show`               |        | `<plan>`                                                                                                     | Its limits and its features                                                  |
| `create`             | `add`  | `<name>` the limits below, `--description` `--feature` `--limit` `--file/-F`                                 | Makes one                                                                    |
| `update`             | `edit` | `<plan>` `--name`, the same limits, `--description` `--add-feature` `--remove-feature` `--limit` `--file/-F` | Changes what is given                                                        |
| `delete`             | `rm`   | `<plan>...`                                                                                                  | Deletes them, after a confirmation or `--yes`                                |
| `features`, `limits` |        |                                                                                                              | The features a plan can include, the settings of the workspaces it can limit |

`bp admin settings`: those of the whole instance, named by their keys; completion shows their titles.

| Command | Alias | Arguments, flags                          | Does                                                     |
|---------|-------|-------------------------------------------|----------------------------------------------------------|
| `list`  | `ls`  | `[search]` `--category` `--changed`       | Key, value, default, title, by key                       |
| `get`   |       | `<setting>` `--reveal`                    | What it does, takes and has; its value alone in a script |
| `set`   |       | `<setting> [value]` `--default` `--stdin` | Changes it, or gives it back its default                 |

`bp admin storages`: a storage is named by its name or its id.

| Command    | Alias  | Arguments, flags                                                                   | Does                                                                         |
|------------|--------|------------------------------------------------------------------------------------|------------------------------------------------------------------------------|
| `list`     | `ls`   | `[search]` `--type` `--limit/-L` `--all`                                           | Name, type, whether it is the default one, size of its files, where they are |
| `show`     |        | `<storage>` `--reveal`                                                             | Its settings, its secret key left out                                        |
| `create`   | `add`  | `<local\|s3\|azblob> <name>` the settings below, `--stdin` `--file/-F` `--default` | Makes one, once the server could write there                                 |
| `validate` |        | `<storage\|local\|s3\|azblob>` the same                                            | Has the server write there, and changes nothing                              |
| `update`   | `edit` | `<storage>` `--name`, the same settings                                            | Changes what is given                                                        |
| `default`  |        | `<storage>`                                                                        | Makes it that of the new workspaces                                          |
| `delete`   | `rm`   | `<storage>...`                                                                     | Forgets them, after a confirmation or `--yes`                                |

`bp admin providers`: the social sign-in; a provider is named by its id (`google`, `apple`, `microsoft`, `linkedin`, `github`) or its name.

| Command     | Alias | Arguments, flags                                                           | Does                                                                      |
|-------------|-------|----------------------------------------------------------------------------|---------------------------------------------------------------------------|
| `list`      | `ls`  |                                                                            | Whether each is on, has its credentials, and its redirect URL to register |
| `set`       |       | `<provider>` `--client-id` `--stdin`, and `--team-id` `--key-id` for Apple | Gives its credentials, those given only                                   |
| `on`, `off` |       | `<provider>`                                                               | Offers it, or stops, after a confirmation or `--yes`                      |

`bp admin nodes`: the servers of the calls (SFU and TURN); a node is named by its name or its id.

| Command       | Alias  | Arguments, flags                                                                                               | Does                                                                              |
|---------------|--------|----------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------|
| `list`        | `ls`   | `[search]` `--type` `--limit/-L` `--all`                                                                       | Name, type, state, health, load over capacity, calls, version, when last seen     |
| `show`        |        | `<node>`                                                                                                       | Its details and its load                                                          |
| `create`      | `add`  | `<sfu\|turn> <name>` `--url` (SFU) or `--turn-url` (TURN, repeatable) `--capacity` `--region` `--draining`     | Registers one, and shows its key once                                             |
| `update`      | `edit` | `<node>` `--name` `--url` `--turn-url` `--capacity` `--region`                                                 | Changes what is given                                                             |
| `drain`       |        | `<node>` `--wait` `--max-wait`                                                                                 | Stops giving it new calls or relays, and waits until nothing uses it              |
| `activate`    |        | `<node>`                                                                                                       | Puts it back in service                                                           |
| `replace-key` |        | `<node>` `--drop-old`                                                                                          | Gives it a new key, after a confirmation or `--yes`, and shows it once            |
| `delete`      | `rm`   | `<node>` `--force`                                                                                             | Deletes it, after a confirmation or `--yes`; in use, only with `--force`          |
| `keys`        |        |                                                                                                                | The state of the keys of the calls, never the keys                                |
| `rotate-key`  |        | `<room\|turn>` `--drop-old`                                                                                    | Replaces a key; `--drop-old` refuses the previous ones at once, after a confirmation |

- **Settings of a storage:** `--root-path` and `--file-mode` (octal) for `local`; `--bucket`, `--endpoint`, `--region`, `--access-key` and `--path-style` for `s3`; `--account-url` and `--container` for `azblob`. A flag of another type is refused. `--file` has them under the names of the API (`root_path`), `file_mode` as a text being octal; the flags go over it.
- **Secret key of a storage** (`secret_key` of `s3`, `account_key` of `azblob`, for Azurite only): asked for, read with `--stdin`, or in `--file`; never a flag.
- **Changing a storage:** the server replaces its settings whole. bp reads them with their secret, changes what is given and sends them back, so the secret needn't be given again. Its files aren't moved, so bp asks first when it has some.
- **Deleting a storage** that workspaces or files use is refused.
- **Values of the settings** are written as people do: `on` and `off`, times as `45s`, `1h30m`, `7d` or `1w`, dates as `2026-12-24`. bp checks their type, bounds and choices before the server does. The JSON modes keep the server's form (a time in nanoseconds), but a value shown by `--reveal` is decoded.
- **Secret settings** are hidden everywhere but in `get --reveal`, and never taken as an argument: `set` asks for them, or reads `--stdin`. A setting with a warning asks first.
- **Credentials of a provider** are settings of the instance (`auth.<provider>.client_id`...), and its switch is `auth.methods.<provider>`: `bp adm settings` reads and changes them too. The client secret, or Apple's private key (the `.p8` file), is asked for or read with `--stdin`, never a flag. They are saved one by one: when one fails, bp says which were changed.
- **Limits of a plan:** `--users`, `--storage` (`500MB`, `1.5GB`, 1024 bytes a KB), `--messages`, `--projects`, `--documents`, `--call-participants` and `--call-hours` take a number or `unlimited`; `--limit key=number` caps a setting of the workspaces. 0 is a limit: nothing at all.
- **Features of a plan:** the workspaces that have the plan lose those it doesn't include, so a new plan without `--feature` turns them all off, which bp says. `all` stands for every one.
- **A plan in a file:** `--file` takes JSON with comments, as `show --json` writes it; what the server decides (its id, dates, workspaces) is left out. The flags go over it. In `update`, `null` takes a limit away, its features replace those of the plan, and the settings it doesn't name keep their limit. Only what differs from the plan is sent.
- **Deleting a plan** leaves its workspaces without one.
- **Plans managed outside the instance** are shown, and can be given to a workspace, but not changed nor deleted.
- **A new workspace is empty:** the server doesn't add who creates it, so bp says how to add its first member. With `--owner`, the user, the plan and the storage are found before anything is made; a workspace whose owner is refused afterwards exists all the same, and bp says both.
- **Names:** a member has a first and a last name in each workspace. Without the flags, they get the one they have there, in the instance, or in all their other workspaces when it is the same everywhere; else a form asks, and a script fails.
- **Deleted workspaces** are kept for the days of the setting `workspaces.workspaces.purge_days` (as the servers name it; 30 when it can't be read), which `list` and `show` count.
- **Descriptions:** `update --description ""` empties it.
- **Without a storage:** `create --no-storage` makes a workspace that has none, even when the instance has a default one: it takes no file, emoji nor profile picture until `update --storage` gives it one, once. Without the flag, a workspace created before the instance has a default storage gets the first one.
- **What can't be done:** changing a storage once set. A workspace managed outside the instance is only shown.
- **State:** `read-only` and `locked` ask first, and so does giving a storage; `active` doesn't.
- **Who is in a workspace:** the server lists its users without their role: bp reads the workspaces of each, 8 at a time, so `members list` makes a request per user.
- **Data requests:** `export-member` and `erase-member` answer a member's written request; the server logs them. `erase-member` asks a question, then the member's email to type; scripts give `--yes` and `--confirm`. It is in no view.
- **Accounts:** `invited` has no password yet and is inactive until they choose one; `no password` is active and signs in another way; `disabled` can't sign in.
- **Creating a user** is one request, all done or not at all: their account, with the same name in the instance and in each `--workspace` (one at least, repeatable), their role with `--instance-admin`, which asks first, and the invitation to the first workspace. bp says that the mail was sent; when the instance sends none, it shows the link to give them, which is `activation_link` in the JSON modes. An email that has an account is refused: `members add` puts them in a workspace. This `--workspace` hides the global one: the instance is chosen with `bp -w` before the command. In a form, one workspace is asked.
- **Sending an invitation again** (`members resend`) is for members who never chose a password, at most once an hour; the links sent before still work. When the instance sends no mail, bp shows the link to give them, `activation_link` in the JSON modes; from the view, once it closes.
- **My own account:** the server refuses that administrators disable themselves or take back their own role; bp says so before asking them anything. A bot is its integration's: bp only shows it.
- **Names in the instance:** they have their own route. Someone without a name of their own in a workspace shows with that of the instance; the first change there keeps its first and last names. The names of a user are keyed by workspace id.
- **Views of the workspaces:** in the interactive mode, `list` is a view: Enter shows a workspace, `m` opens its members, `n` makes one, `e` changes one, `d` deletes one, `r` restores one. In the members' view, `n` adds a user, `a` makes a member an admin or takes it back, `i` sends someone invited their invitation again, `x` exports their data, `d` removes them. `create` without an argument, and `update` without a flag, open a form.
- **Views of the users:** in `list`, Enter shows a user, `n` creates one, `w` opens their workspaces, `e` changes their account, `r` their names, `x` signs them out, `m` resets their second factors. In their workspaces, `r` changes their name there. `update` and `names` without a flag open a form.
- **View of the plans:** in `list`, Enter shows a plan, `n` makes one, `e` changes one, `d` deletes one. `create` without a name, and `update` without a flag, open three forms: the limits, the features, the limits on settings.
- **View of the settings:** in `list`, Enter changes a setting, `d` gives it back its default.
- **View of the storages:** in `list`, Enter shows a storage, `n` makes one, `e` changes one, `v` checks one, `t` makes one the default, `d` deletes one. `create` without an argument, and `update` without a flag, open a form.
- **View of the providers:** in `list`, Enter shows a provider, `c` gives its credentials, `o` turns it on or off.
- **Key of a node:** `create` and `replace-key` print the variables its server starts with (`SFU_CONTROL_URL` and `SFU_CONTROL_KEY`, or the `TURN_` ones) on stdout, even with `--quiet`, and the rest on stderr: `> node.env` makes a file of variables. In the JSON modes, `key` and `control_url`. In the view, they are shown once it closes. bp keeps no key.
- **Removing a node** without cutting calls: `drain --wait`, stop its server, `delete`. Deleting only disconnects the server, with `--force` too: it is stopped on its host. `--yes` alone never ends a call: a node in use is refused (exit code 6) without `--force`.
- **Waiting** (`drain --wait`) reads the node 4 times a second at first, then every 5 seconds, says what is left when it changes, and goes on through an outage of the server of up to 5 minutes. It fails with the exit code 6 after `--max-wait` (`90s`, `30m`, `1d`; no limit without it), the node still draining, or when someone puts the node back in service. A TURN server stays in use for the minute after it is drained.
- **Warnings** go to stderr in every mode, but not with `--quiet`: the address of an SFU, which the web app has to allow in its Content-Security-Policy (`create sfu`, `update --url`), the previous address of an SFU that has calls, draining the last SFU that gets calls, deleting a node of `INIT_CALLS_NODES`, or a TURN server while `calls.turn_secret` is set, and SFUs that get nothing because the one inside the server (`SFU_EMBEDDED`) gets all the calls. That one is listed, but never changed, and leaves the list 5 minutes after it is turned off; another lost node stays until it is deleted.
- **Processor:** a node that doesn't run on Linux gives 0, which `show` leaves out; the JSON modes keep it.
- **Scripts:** no command of the nodes asks for a recent sign-in.
- **An older server**, without these routes, is the exit code 7.
- **View of the nodes:** in `list`, Enter shows a node, `n` registers one, `e` changes one, `x` drains one, `a` puts one back in service, `r` replaces a key, `d` deletes one, once it said which calls that ends. `create` without an argument, and `update` without a flag, open a form.

## Dependencies

[`apicmd`](../../apicmd/README.md) (checks of a plan or a storage given as JSON), [`app`](../../app/README.md), [`blocks`](../../blocks/README.md) (sizes), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md) (dates), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md) (names among a list, completion values), [`session`](../../session/README.md), [`tui`](../../tui/README.md), the server's `pkg/api`.
