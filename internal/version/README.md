# version

The version of bp, set at link time by the Makefile and GoReleaser:

```sh
go build -ldflags "-X busypeople.tech/cli/internal/version.semver=v1.2.3 -X busypeople.tech/cli/internal/version.build=abc1234" ./cmd/bp
```

| Function | Returns                               |
|----------|---------------------------------------|
| `Semver` | `v1.2.3`, `0.0.0` for a local build   |
| `Build`  | The commit, empty for a local build   |
| `Full`   | `v1.2.3-abc1234`, or the semver alone |
