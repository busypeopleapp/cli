# me

`bp me`: my profile in the workspace, my account and how I sign in, the apps I connected, and my data. My encryption identity and devices are in [`bp e2ee`](../e2ee/README.md), my status in [`bp presence`](../presence/README.md).

## Usage

```go
commands := []app.CommandFunc{me.Command}
```

```sh
bp me                                     # my profile
bp me update --position Designer --timezone Europe/Paris
bp me picture set me.png
bp me password                            # asks for them
bp me sessions ls
bp me sessions end-others
bp me mfa totp --name Phone               # a QR code, then a code
bp me export create && bp me export download -o ~/Downloads

# In a script: confirm it is me first, for the changes that need it
printf %s "$PASSWORD" | bp me confirm --stdin
bp me mfa recovery-codes --yes > codes.txt
```

| Command                     | Alias              | Arguments and flags                              | Does                                                              |
|-----------------------------|--------------------|--------------------------------------------------|-------------------------------------------------------------------|
| `bp me`                     |                    |                                                  | My profile, my account and my second factors                      |
| `bp me update`              |                    | `--position`, `--locale`, `--timezone`           | Changes them; an empty value clears the position or the time zone |
| `bp me picture set`         | `bp me pic set`    | `<file>`                                         | My picture in the workspace; `-` is stdin                         |
| `bp me picture delete`      | `bp me pic rm`     |                                                  | Removes it, once confirmed                                        |
| `bp me password`            | `bp me pw`         | `--stdin`, `--keep-sessions`                     | Changes my password, or sets a first one                          |
| `bp me confirm`             |                    | `--stdin`, `--code`, `--browser`, `--no-browser` | Confirms it is me, for five minutes                               |
| `bp me sessions list`       | `bp me ss ls`      | `--limit/-L`, `--all`                            | Where I am signed in                                              |
| `bp me sessions end`        |                    | `<session>`                                      | Ends one, once confirmed; not the one of this bp                  |
| `bp me sessions end-others` |                    |                                                  | Ends all but this one, once confirmed                             |
| `bp me mfa list`            | `bp me mfa ls`     |                                                  | My second factors, then the trusted browsers                      |
| `bp me mfa totp`            |                    | `--name`                                         | Adds an authenticator app                                         |
| `bp me mfa recovery-codes`  | `bp me mfa codes`  |                                                  | Replaces my recovery codes, once confirmed                        |
| `bp me mfa delete`          | `bp me mfa rm`     | `<factor>`                                       | Removes a factor, or stops trusting a browser, once confirmed     |
| `bp me identities list`     | `bp me id ls`      |                                                  | The sign-in providers linked to my account                        |
| `bp me identities unlink`   |                    | `<provider>`                                     | Unlinks one, once confirmed                                       |
| `bp me apps list`           | `bp me apps ls`    |                                                  | The apps I connected to the workspace                             |
| `bp me apps calls`          |                    | `<app>`, `--limit/-L`, `--all`                   | What an app did as me                                             |
| `bp me apps disconnect`     | `bp me apps rm`    | `<app>`                                          | Disconnects it, once confirmed                                    |
| `bp me setup`               |                    | `--skip`, `--unskip`, `--dismiss`, `--reset`     | What is left to set up, or one change to that checklist           |
| `bp me export create`       | `bp me export new` |                                                  | Asks for a copy of my data                                        |
| `bp me export list`         | `bp me export ls`  |                                                  | My exports, of every workspace                                    |
| `bp me export download`     | `bp me export dl`  | `[export]`, `--output/-o`                        | Downloads one, the latest that is ready by default                |
| `bp me erase`               |                    | `--confirm`                                      | Leaves the workspace for good, and erases my data from it         |

- **Sessions** show what they run on: the browser, the system, then the name their app gave the machine (`macOS · Ada's laptop`), as `bp --device-name` does.
- **A recent sign-in** is what the server wants for my first password, my second factors, my providers and ending my other sessions: it answers 403 `RecentAuthRequired`. In the interactive mode bp then asks for my password, a code of my authenticator app or a confirmation in the browser, and makes the change again. Plain and JSON modes never ask: the change exits 5 and names `bp me confirm`, which a script runs first. A 401 there is a wrong password or code, never an ended session.
- **Passwords** are asked for without being shown, or read from stdin with `--stdin`: never an argument, which other programs of the machine could see. The current one and the new one are two lines; an account without password gives the new one alone.
- **`update`** sends only what is given. My name isn't there: the admins of the workspace change it. Neither is the theme, a preference of each app (`bp config set theme`).
- **Recovery codes** are alone on stdout, the rest on stderr: they can go to a file. The key of an authenticator app is on stderr, with its QR code in the interactive mode.
- **Security keys** are listed and removed here, and added in the web app: they need a browser.
- **`erase`** asks a question, then the workspace's slug, which the server checks. A script gives both `--yes` and `--confirm <slug>`: neither is enough alone.

## Dependencies

[`app`](../../app/README.md), [`blocks`](../../blocks/README.md) (sizes), [`complete`](../../complete/README.md), [`conversation`](../../conversation/README.md) (dates), [`download`](../../download/README.md), [`exitcode`](../../exitcode/README.md), [`i18n`](../../i18n/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`refs`](../../refs/README.md), [`session`](../../session/README.md), [`tui`](../../tui/README.md), [`upload`](../../upload/README.md) (errors of a transfer).
