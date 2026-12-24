# api

`bp api`: raw calls to any route of the API, with the session of `bp auth`, for what no other command does yet, and for scripts.

## Usage

```go
commands := []app.CommandFunc{api.Command}
```

```sh
bp api ws GET /projects
bp api ws POST /projects -f name=Website -f private:=true
bp api ws PATCH /tasks/01J... -d @task.json
bp api ws GET /projects --paginate --jq '.list[].name'
bp api adm GET /settings -v
bp api routes post projects
bp api describe POST /projects
```

- **Session:** `workspace` uses the workspace's (`--workspace`, else the current one; an admin host is refused); `admin` an instance's administration (`app.State.AdminSession`): `--workspace`, else the admin session of the current workspace's instance, else the only one. `BP_TOKEN` works as for every command. The request carries the client's name, the token and, for a workspace, `X-BusyPeople-Workspace` (`session.Request`).
- **Method and path:** the method is optional: GET, or POST when a body is given. The path starts with `/` and may hold a query; `-Q key=value` adds to it. `/saas/*` routes, made for a managing service, are refused.
- **Editor (`-e`):** opens the editor (the `editor` preference, `$VISUAL`, `$EDITOR`) on the template of the route's body (see [`apicmd`](../../apicmd/README.md)). Every field has a comment, required fields are filled in, and optional ones are commented out. bp checks the body against the route's schema and reopens the editor, the problems at the top, until it is right. An empty file sends nothing. A path the index doesn't know gets an empty object to fill. `-e` is a prompt: interactive mode only, and not with `-d` or `-f`.
- **Body:** `-d` is JSON as is, `@file`, or `-` for stdin, checked before sending. `-f key=value` builds an object: a string, `key:=JSON` for any JSON value, dotted keys for nested objects. GET and HEAD take no body. `Content-Type: application/json` unless `-H` sets one.
- **Answer:** JSON is printed indented, keys in the server's order, colored in a terminal; compact with `--jsonl`; `--jq` filters it. Anything else, and everything with `--raw`, is printed as is. `-o file` writes it to a file. The status (`200 OK`) goes to stderr in the interactive and plain modes.
- **Errors:** an answer outside 2xx is printed too, and bp exits with its code: 3 for 401, 4 for 404 and 410, 5 for 403, 6 for 409 and 412, 7 for 426, 1 otherwise. Usage errors exit 2.
- **Pagination:** `--paginate` (GET only) asks for every page through `Range` (`internal/paging`) and merges their `list` into one `{"list": [...]}`; with `--jsonl`, one item per line as each page arrives. An answer without `list` is an error.
- **Routes (`routes`, `ls`):** the routes of the API index ([`apicmd`](../../apicmd/README.md)) with method, path, access and summary. Every word given must be in the method, the path or the summary; `--tag` keeps one tag. Access comes from the route's security scheme: anyone, any user, workspace members, workspace admins or instance admins. `--json` adds tags and integration scope. Routes made for a managing service (`/saas/*`) are left out.
- **Describe (`describe`, `desc`):** one route in Markdown: summary, access, integration scope, tags, parameters (not the workspace header bp sets), the body (the `-e` template for JSON, a table of fields otherwise), answers and the fields of the first successful one. A concrete path (`/projects/0199...`) finds its route. `--json` gives the route and every schema it refers to.
- **Completion:** the method, then the paths of the routes `workspace` or `admin` can call (instance admin routes only with `admin`). The shells don't send the word being typed, so bp prints whole paths: every route of the method, plus, for each route with parameters, the path with its first parameter filled with real values (up to 20 items, read through the session and cached for a minute) and the item's name in the description. `-Q` completes the route's query parameters (`name=`) and `-f` its body fields (`name=` for strings, `name:=` otherwise). Without a session, paths complete without real values.
- **`--verbose`** (global) prints every request and answer with their headers on stderr, the token masked ([`httplog`](../../httplog/README.md)).

## Commands

| Command            | Alias  | Arguments, flags                                                                     | Does                                                    |
|--------------------|--------|--------------------------------------------------------------------------------------|---------------------------------------------------------|
| `bp api`           |        |                                                                                      | Call any route of the API                               |
| `bp api workspace` | `ws`   | `[method] <path>` `-d` `-e` `-f...` `-Q...` `-H...` `--paginate` `--raw` `-o <file>` | Calls a route with the workspace's session              |
| `bp api admin`     | `adm`  | same                                                                                 | Calls a route with an instance administration's session |
| `bp api routes`    | `ls`   | `[filter...]` `--tag <tag>`                                                          | Lists the routes, with who may call them                |
| `bp api describe`  | `desc` | `<method> <path>`                                                                    | Shows a route: access, parameters, body, answers        |

## Dependencies

[`apicmd`](../../apicmd/README.md), [`app`](../../app/README.md), [`complete`](../../complete/README.md), [`exitcode`](../../exitcode/README.md), [`output`](../../output/README.md), [`paging`](../../paging/README.md), [`session`](../../session/README.md), the server's `pkg/api`.

## Configuration

| Source                        | Does                                                 |
|-------------------------------|------------------------------------------------------|
| `--workspace`, `BP_WORKSPACE` | The workspace, or the admin host with `bp api admin` |
| `BP_TOKEN`                    | The token instead of the stored session              |
| `--verbose`, `BP_VERBOSE`     | Requests and answers with their headers, on stderr   |
| `--timeout`, `BP_TIMEOUT`     | Each request's timeout                               |
| `editor`, `VISUAL`, `EDITOR`  | The editor of `-e`                                   |
