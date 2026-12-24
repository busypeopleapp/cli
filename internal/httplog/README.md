# httplog

Prints the requests bp sends and the answers it gets, with their headers, for `--verbose`. `internal/app` wraps the transport of `State.HTTP` with it, so every command shows its calls.

## Usage

```go
client := &http.Client{Transport: &httplog.Transport{Next: http.DefaultTransport, Out: os.Stderr}}
```

```text
> GET https://api.example.com/projects
> Authorization: Bearer ***
> X-Busypeople-Workspace: 0199a000-...
< HTTP/1.1 200 OK (84ms)
< Content-Range: items=0-99/250
< Content-Type: application/json
```

| Type / value | Does                                                                                                                                           |
|--------------|------------------------------------------------------------------------------------------------------------------------------------------------|
| `Transport`  | Prints each request (`>`) and its answer (`<`, or the error), headers sorted, each exchange in one piece, then hands them on                   |
| `Masked`     | What `Authorization`, `Proxy-Authorization` (after their scheme), `Cookie`, `Set-Cookie` and `X-BusyPeople-Device` show instead of their value |

Bodies are not printed: `bp api` prints the answer's.

## Dependencies

None.

## Configuration

| Source                    | Does                         |
|---------------------------|------------------------------|
| `--verbose`, `BP_VERBOSE` | Turns it on (`internal/app`) |
