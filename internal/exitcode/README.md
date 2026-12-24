# exitcode

The exit codes of bp, the same for every command. Scripts rely on them: never renumber one.

| Code | Constant          | Meaning                               | HTTP statuses (`ForStatus`) |
|------|-------------------|---------------------------------------|-----------------------------|
| 0    | `OK`              | Success                               | 2xx, 3xx                    |
| 1    | `Failure`         | Any other error                       | any other                   |
| 2    | `Usage`           | Wrong command line                    |                             |
| 3    | `Unauthenticated` | Not signed in, or the session expired | 401                         |
| 4    | `NotFound`        | Not found                             | 404, 410                    |
| 5    | `Forbidden`       | Forbidden                             | 403                         |
| 6    | `Conflict`        | Conflict with the server's state      | 409, 412                    |
| 7    | `ServerTooOld`    | Server too old for this command       | 426                         |

## Usage

```go
return exitcode.New(exitcode.NotFound, loc.Errorf("no task #%d", number))
code := exitcode.ForStatus(res.StatusCode)
```

`Error` (made by `New`) carries its code; it is a urfave/cli `ExitCoder`, so `app.ExitCode` returns it. Usage errors are `app.UsageError`.
