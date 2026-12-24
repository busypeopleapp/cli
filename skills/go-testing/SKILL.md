---
name: go-testing
description: How tests are written in bp. Covers external test packages, testify, running a command through app.Run with buffers, httptest servers standing in for a BusyPeople instance, golden files for the plain and JSON outputs, teatest for Bubble Tea views, and how to run tests. Use when writing, fixing or reviewing any *_test.go file.
---

# Go testing

## Rules

- Tests MUST use external test packages (`package xxx_test`), never internal (`package xxx`).
- Do NOT use `export_test.go`. Export what needs to be tested directly.
- Functions only used for testing live in `internal/testhelpers/`, never in production code.
- Use `testify`: `require` for fatal checks, `assert` for non-fatal.
- `t.Parallel()` in every test and subtest that touches no process-wide state. Never `os.Setenv`, `os.Chdir` or the real `~/.config/busypeople`: pass a `getenv` function and a `t.TempDir()` config folder instead.
- Use Go's `new(value)` builtin for pointers to values, not a custom `ptr()` helper.

## Commands

Run a command the way a user does, through `app.Run(ctx, args, getenv, stdin, stdout, stderr)` with `bytes.Buffer`s, and assert on the exit code (`internal/exitcode`), stdout and stderr. See `internal/app/app_test.go`. Always pass `--config-dir t.TempDir()` (or `BP_CONFIG_DIR` in the fake environment). `testhelpers.Run(t, env, commands, args...)` does it for a command package: it gives `BP_CONFIG_DIR` and `BP_CACHE_DIR` temporary folders unless `env` sets them, an empty stdin, and returns the code, stdout and stderr (see `internal/commands/doctor/doctor_test.go`). `testhelpers.NewFakeTerminal` stands in for a terminal that answers the image queries (kitty, XTVERSION, cell size, DA1).

- Buffers are not terminals: the mode is plain unless the test passes `--json`, `--jsonl` or `--jq`. Interactive views are tested on the Bubble Tea model directly: `teatest` runs it as a program (send keys in order, then check `FinalModel`), and calling `Update` and `View` directly checks the states in between. Don't wait for whole texts in teatest's output: Bubble Tea v2 redraws only the cells that change. `testhelpers.TUIEnv` gives an 80x24 English `tui.Env` without colors; forms read their keys from `Env.In` (`strings.NewReader("y\r")`).
- Commands that call a server run against an `httptest.Server` that serves the routes the test needs (the real `pkg/api` client talks to it). Assert on the requests it received too: method, path, headers (`X-Busypeople-Workspace`, `Accept-Language`), body. `testhelpers.NewInstance` is a ready one (discovery, version, workspaces by slug, sessions): run bp with `testhelpers.RunSystem` and its `Transport`, which reaches it from any host (`http://team.example.com`), its `Browser` as `OpenURL` for the sign-in, and a `testhelpers.Keyring`. Without a `Transport`, `RunSystem` refuses every request, and nothing reaches the real browser or keychain. For workspace commands, `testhelpers.SignIn(t, mypkg.Command)` signs in to the seeded workspace (`Instance.Seed`: groups, projects, tasks, members...); `Run` runs `bp -n`, and `Answer("POST /projects", 201, out)` adds a route whose requests `Calls()` returns (method, path, query, body). Seeded lists answer 206 for a part, as the server does: test `-L 1` too.
- Plain and JSON outputs of a command are compared with golden files in the package's `testdata/`; `go test ./... -update` rewrites them (check the diff before committing).
- Completion: run the command with `--generate-shell-completion` last (`run(t, env, "tasks", "view", "--generate-shell-completion")`) and assert on the `value:description` lines printed; the word being typed is passed only when it is a flag. Point `BP_CACHE_DIR` at `t.TempDir()` when the values go through the cache.

## Running

- All: `make test` (gotestsum, `-race -vet off -timeout 2m ./...`). `JUNIT_FILE` sets where its JUnit report goes.
- One package: `go test -vet off ./internal/output/...`
- One test: `go test -vet off -run TestObject ./internal/output/...`
- Coverage: `make cover`.
- End to end: `make e2e`, with Docker, runs bp beside the real web app and server ([`internal/e2e`](../../internal/e2e/README.md)). Run it when the encryption, the private chats or the sign-in change; `make test` skips it.
