---
name: upgrade-deps
description: How to upgrade Go dependencies of bp safely, tools included, and the checks to run afterwards. Use when asked to update, upgrade or bump dependencies, go.mod or go.sum, or a specific module such as urfave/cli, Bubble Tea or the server's pkg/api.
---

# Upgrading dependencies

## Steps

1. Upgrade everything, tools included: `go get -u ./... tool`
2. Re-apply the pins below, if any, then `go mod tidy`.
3. Check for major versions: `go get -u` never moves to a new major module path (`/v3` → `/v4`). When a dependency breaks, look for a newer major with `go list -m -versions <module>/vN`.
4. `busypeople.tech/server/pkg/api` is versioned with the server (tags `pkg/api/vX.Y.Z`): move it to the server release bp targets (a change that needs more may use a commit of the server's `next` until that release, see [`next-branch`](../next-branch/SKILL.md)), and check `bp doctor` against a server of that version. `bp api` reads that version's OpenAPI document (`api.OpenAPIJSON`), and pkg/api refuses servers of an older minor version: moving it raises the server version bp needs, so say so in the report.
5. Regenerate and verify:
   ```sh
   make generate && make lint && make test
   ```
6. Report what changed, what is pinned and why. Commit only when the user asks.

## Known pins

When a module has to stay at a version, add it here with the reason, in an aligned table (module, pinned at, why).

| Module                  | Pinned at                                  | Why                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
|-------------------------|--------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `charm.land/glamour/v2` | `v2.0.2-0.20261125143641-1dec67b96dcb`     | `charm.land/glow/v3` v3.1.0 (the reader of `internal/output`) needs this commit's `WithImageCache`, which v2.1.0 dropped. `go get -u` moves glamour to v2.1.0 and breaks the build: pin it back until a glow release builds with v2.1.0 or later                                                                                                                                                                                                                                      |
| `charm.land/glow/v3`    | `v3.1.0`, replaced by `./third_party/glow` | Patched with charmbracelet/glow#1112 (the pager's `?` help shown off screen, #1111), plus our own `/` search in the pager (glow #1042), edit hooks, and iTerm2 and sixel pictures. When a release holds the fix: delete `third_party/glow`, the `replace` and `replace-local` of `configs/golangci.yaml`, then `go get` that release (they go with it, see `third_party/glow/README.md`). `go install ...@version` refuses a module with a `replace`: `go install busypeople.tech/cli/cmd/bp@latest` works only once it is gone |
