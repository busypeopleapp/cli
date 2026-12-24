# commitmsg

Git `commit-msg` hook that validates and auto-fixes commit message scopes.

## Behavior

1. **Conventional Commits** — the message must follow the [Conventional Commits](https://www.conventionalcommits.org/) format. Non-conforming messages cause the commit to fail.
2. **Valid scopes** — scopes must be from the allowed set: `documentation`, `foundation`, `general`, `packaging`, `tooling`, `translations`. Invalid scopes cause the commit to fail.
3. **Auto-fix scopes** — staged files are matched against glob patterns to determine required scopes. The hook automatically:
   - **Adds missing scopes** to the commit message.
   - **Removes extra scopes** (valid but not needed by the staged files).
   - **Keeps `general`** — the `general` scope is never auto-removed.
   - **Drops the parentheses** when no scope is left (`chore: ...`, not `chore(): ...`).

## Scope mapping

| Glob pattern                          | Required scope  |
|---------------------------------------|-----------------|
| `cmd/bp/**`                           | `foundation`    |
| `internal/**`                         | `foundation`    |
| `locales/*.go`                        | `foundation`    |
| `go.mod`, `go.sum`                    | `foundation`    |
| `locales/**/*.po`, `locales/**/*.pot` | `translations`  |
| `packaging/**`                        | `packaging`     |
| `README.md`, `**/README.md`, `docs/**`| `documentation` |
| `LICENSE.md`, `CONTRIBUTING.md`       | `documentation` |
| `CODE_OF_CONDUCT.md`, `SECURITY.md`   | `documentation` |
| `cmd/analysis/**`, `cmd/githooks/**`  | `tooling`       |
| `cmd/xgettext/**`, `cmd/locales-update/**` | `tooling`  |
| `configs/**`, `scripts/**`            | `tooling`       |
| `.github/**`                          | `tooling`       |
| `.editorconfig`, `Makefile`           | `tooling`       |
| `AGENTS.md`, `CLAUDE.md`              | `tooling`       |
| `skills/**`, `.claude/skills`         | `tooling`       |
| `.gitignore`                          | `tooling`       |
| `.git-templates/**`                   | `tooling`       |

## Installation

```bash
make install-hooks
```

This sets `core.hooksPath` to `.git-templates/hooks`, so git runs the hooks from the repository and changes to them apply without reinstalling.
