# e2e

End-to-end tests: bp beside the published web app and server, all real. They catch what the tests of each package can't, their fake server being ours: that bp and the other apps read each other.

## Usage

```sh
make e2e
BP_E2E_WEB_IMAGE=ghcr.io/busypeopleapp/web:latest make e2e
```

It needs Docker, takes about 2 minutes, and downloads the images the first time. `make test` skips these tests.

| Test              | Checks                                                                                                                                                                                                                                               |
|-------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `TestPrivateChat` | bp signs in through the web app; Alice in bp and Bob in the web app exchange messages, reactions, changes and files in an end-to-end encrypted chat; bp then adds a browser to Alice's devices, the web app a bp to Bob's, and the four of them talk |
| `TestAdmin`       | `bp admin` with the session of the administrator: a workspace is made, changed, filled, deleted and restored; users, plans, settings, storages and sign-in providers are managed; the data of a member is exported, downloaded, then erased          |

## How it works

- **The instance** is [`testdata/compose.yaml`](testdata/compose.yaml), a stack per test on a network of its own (the tests run side by side): the server and what it needs, the web app behind Caddy, a mail catcher for the invitations, and a headless Chrome. On that network `example.com` is Caddy, with a certificate made for the run: nothing is looked up outside, and nothing changes on the machine (no hosts file, no trusted certificate). Ports are free ones of `127.0.0.1`, and the stack is deleted at the end.
- **bp** runs in the test, with its real commands, through [`testhelpers`](../testhelpers/README.md): files and keychain of its own, and a transport that leads `example.com` to the stack.
- **The web app** is driven by [chromedp](https://github.com/chromedp/chromedp), each person in a browser profile of their own, by the labels and `data-slot` names of its pages: a new version of the web app may need new ones in `web_test.go`.
- **When it fails**, the test shows the logs of the server and the browsers' consoles, and `make e2e` keeps a picture of each browser in `dist/e2e/`.

## Limits

- bp's live socket isn't tested: it only takes the TLS settings of a transport, and would look `api.example.com` up.
- The web app keeps the devices of a member 10 seconds, and takes out of a chat those it doesn't know: the tests wait before they add one.
- A browser added by another device doesn't read what was said before: the web app reads the key backup only when it is opened with its password.

## Dependencies

[`commands`](../commands/README.md), [`exitcode`](../exitcode/README.md), [`session`](../session/README.md), [`testhelpers`](../testhelpers/README.md), the server's `pkg/api`, [chromedp](https://github.com/chromedp/chromedp).

## Configuration

| Variable              | Default                                              | Does                           |
|-----------------------|------------------------------------------------------|--------------------------------|
| `BP_E2E`              |                                                      | Runs the tests, when not empty |
| `BP_E2E_SERVER_IMAGE` | The release `go.mod` requires, see `stack_test.go`   | The server's image             |
| `BP_E2E_WEB_IMAGE`    | Its latest release then, see `stack_test.go`         | The web app's image            |
