# live

Tells a command when something changed in the workspace, as it happens: through the server's realtime socket (`busypeople.tech/server/pkg/realtime`), or by asking regularly while there is none. `Stream` hands over the frames themselves.

## Usage

```go
w := live.Watcher{
	APIURL: ws.APIURL, Client: client, HTTP: st.HTTP,
	Match: func(f realtime.Frame) bool { return f.Type == realtime.FrameChatEvent && f.Chat == chat },
	Read:  func(ctx context.Context) error { return printWhatIsNew(ctx) },
}
return w.Run(ctx)
```

The socket delivers a frame at most once, and nothing sent while it was closed. So frames only say that something changed: `Read` asks the API for the changes since the last one it knows, and misses none.

| Field or method                    | Does                                                                                                                                                          |
|------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Watcher.APIURL`, `Client`, `HTTP` | The API, a client of the session (it gets the tickets), and the HTTP client whose TLS configuration the socket uses                                           |
| `Watcher.Match`                    | Which frames announce a change                                                                                                                                |
| `Watcher.Read`                     | Reads it: at the start, on each frame matched, each time the socket opens, and every `Every` while it is not open                                             |
| `Watcher.Workspace`, `Chat`        | A public channel the user is not in: the server only sends its changes to those who watch it                                                                  |
| `Watcher.Every`                    | `DefaultEvery` (5 s) without it                                                                                                                               |
| `Stream.APIURL`, `Client`, `HTTP`  | Those of `Watcher`                                                                                                                                            |
| `Stream.Frame`                     | Gets each frame, in order; its error ends `Run`                                                                                                               |
| `Stream.Opened`, `Closed`          | Optional: told when the socket opens (again or not), and closes, with why and when it is tried again                                                          |
| `Stream.Run`                       | Runs until the context ends (no error), `Frame` fails, the session ends (`realtime.ErrSessionEnded`) or the server has no realtime (`realtime.ErrNoRealtime`) |
| `Watcher.Run`                      | Runs until the context ends (no error) or `Read` fails for good; the errors of the network and of the server (5xx, 429) are tried again                       |

A server without realtime (`NoRealtime`) is read every `Every`. When the session ends, `Read` fails with the API's 401.

Use `Stream` only to show the frames as they are (`bp events stream`): what is sent while the socket is closed is lost.

## Dependencies

`busypeople.tech/server/pkg/api`, `busypeople.tech/server/pkg/realtime`.
