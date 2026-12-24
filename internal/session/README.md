# session

Keeps bp's sessions: the workspaces signed in to (`workspaces.toml`), their tokens (the OS keychain, or `tokens/`), the sign-in through the browser, and the API client of a workspace ([`busypeople.tech/server/pkg/api`](https://pkg.go.dev/busypeople.tech/server/pkg/api)). bp knows no built-in instance: every instance is found from an address the user gives.

## Usage

```go
addr, err := session.ParseAddress("team.example.com")     // https unless a scheme is given
d, err := session.Discover(ctx, httpClient, addr)         // GET /.well-known/busypeople.json
slug, ok := d.Slug(addr.Hostname)                         // "team"; admin.<app domain> is no workspace
c, err := session.NewClient(ctx, httpClient, d.APIURL, workspaceID, device, nil)
res, err := session.SignIn{Origin: addr.Origin, API: c, OpenURL: open, Show: show}.Run(ctx)
_, err = session.Tokens{Dir: configDir, Keyring: session.OSKeyring()}.Set(addr.Host, res.Token)
```

**Sign-in**, as the desktop and mobile apps do: bp makes a PKCE verifier and its S256 challenge and a state, then opens the web app's `/app/authorize` page with them and a `redirect_uri`. The user signs in there by any method, with the second factor, and the page calls `POST /sessions/app`:

- **Loopback** (default): `redirect_uri` is `http://127.0.0.1:<port>/callback`, served by bp. The browser brings the code and the state, which bp checks, then goes on to the web app's `/app/authorized` page.
- **Out of band** (`NoBrowser`): `redirect_uri` is `urn:ietf:wg:oauth:2.0:oob`. The page shows a 12-character code, which the user types (`ReadCode`). A code the server refuses is asked for again (`WrongCode`): the link still works.

bp then trades the code and its verifier at `POST /sessions` (with `X-BusyPeople-Workspace` for a workspace, without for the admin host) for a long session: 31 days, extended by `GET /sessions/refresh` (`Refresh`).

**Keys:** a session is known by the web app's host (`team.example.com`, `admin.example.com`), which also covers the admin host, which has no workspace id.

| Function / type                   | Does                                                                                                                                                                     |
|-----------------------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `ParseAddress`, `Address`         | A web app address: URL or bare host, https by default                                                                                                                    |
| `Discover`, `Discovery`           | The API's URL and the app domain, from `/.well-known/busypeople.json`; `ErrNotBusyPeople`                                                                                |
| `Discovery.Slug`, `AdminHostname` | The workspace of a host; the admin host                                                                                                                                  |
| `SignIn`, `Result`                | The browser sign-in: token, end, user                                                                                                                                    |
| `SignIn.Confirm`                  | The same page (`intent=reauth`), to confirm it is the user: the session counts as a recent sign-in for five minutes (`POST /sessions/reauth`)                            |
| `NewClient`, `ClientName`         | An API client (`cli/<version>`), its server version checked                                                                                                              |
| `Refresh`                         | Extends a session: its new token and end                                                                                                                                 |
| `Request`                         | A request of any route (`bp api`) with a client's headers: client name, workspace, token; sent with an `http.Client`, its answers come back as they are, errors included |
| `StallTransport`, `ErrStalled`    | Ends a request once no byte moved, either way, for its `Timeout`: for transfers, which may take any time as long as they go on                                           |
| `LoadWorkspaces`, `Workspaces`    | `workspaces.toml`: `Find` (alias, host, URL, id, slug), `Put`, `Remove`, `Save`                                                                                          |
| `Workspace`                       | A workspace or admin host signed in to: host, URLs, ids, user, alias, session's end                                                                                      |
| `Tokens`, `Keyring`, `OSKeyring`  | The tokens: keychain, else `tokens/<host>` files                                                                                                                         |

## Dependencies

[`config`](../config/README.md) (file names), [`version`](../version/README.md) (`ClientName`), the server's `pkg/api`, and [zalando/go-keyring](https://github.com/zalando/go-keyring) for the keychain.

## Configuration

| File or source    | Holds                                                                                    | Mode              |
|-------------------|------------------------------------------------------------------------------------------|-------------------|
| `workspaces.toml` | `current`, and one `[[workspace]]` per host: URLs, ids, name, user, alias, session's end | 0600              |
| OS keychain       | The tokens, service `busypeople`, account the host                                       |                   |
| `tokens/<host>`   | A token, only when the keychain is missing or refuses (`:` of a port becomes `_`)        | 0600, folder 0700 |
