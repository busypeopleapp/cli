# browser

Opens links in the user's browser (the sign-in, `bp open`, `--web`) and files in the OS's viewer (`bp f show --open`).

## Usage

```go
open := browser.Opener(os.Getenv)
err := open("https://team.example.com/app/authorize?…") // ErrNoBrowser when there is none
```

The browser is started and left running: `Opener` doesn't wait for it.

| Function / type | Does                                                                                                                         |
|-----------------|------------------------------------------------------------------------------------------------------------------------------|
| `Opener`        | The function that opens a link                                                                                               |
| `OpenFile`      | Opens a file in the OS's viewer, whatever `BROWSER` says. The OS runs a program it is given: the caller opens documents only |
| `ErrNoBrowser`  | No browser command, or none found in `PATH`                                                                                  |

## Dependencies

None of bp's packages.

## Configuration

| Source    | Default                                                                                    | Does                                                             |
|-----------|--------------------------------------------------------------------------------------------|------------------------------------------------------------------|
| `BROWSER` | `open` (macOS), `xdg-open` (Linux, BSDs), `rundll32 url.dll,FileProtocolHandler` (Windows) | The browser command; its first entry when it lists several (`:`) |
