# AGENTS.md

Guidance for AI coding agents working in this repository: `bp`, the BusyPeople command line app (Go module `busypeople.tech/cli`). The rules below always apply. Topic details live in skills under [`skills/`](skills/) (exposed to Claude Code through the `.claude/skills` symlink); read the matching skill before working on that topic.

## Commands

| Task                 | Command                                                                                   |
|----------------------|-------------------------------------------------------------------------------------------|
| Dependencies         | `make deps`                                                                               |
| Code generation      | `make generate` (go generate, then formatting)                                            |
| Build                | `go build ./cmd/bp`, `make install` (into `$GOBIN`), `make go-build` (every platform)     |
| Lint                 | `make lint` (generated files, go lint with formatting, funclayout, licenses, i18n, shell) |
| Test                 | `make test`, or `go test -vet off [-run TestName] ./path/to/pkg/...`                      |
| Completion in shells | `make completion-check` (bash and zsh here, fish and pwsh here or in Docker)              |
| Linux packages       | `make packages-check` (signed, installed in Debian and Fedora containers)                 |
| End-to-end           | `make e2e` (bp beside the real web app and server, in Docker, about 2 minutes)            |
| Everything CI runs   | `make checks` (generate, lint, test, govulncheck, builds of every platform)               |
| Translations         | `make i18n-update`, then fill `locales/fr_FR/default.po`                                  |
| Release artifacts    | `make snapshot` (GoReleaser into `dist/`, nothing published)                              |
| Full setup           | `make prepare`                                                                            |

## Always-on rules

- **Workflow:** never commit or push on `main` or `next`; the hooks and GitHub refuse it. Branch from `next` and open a pull request to `next` of `busypeopleapp/cli` (the default branch, which gathers the next release; `main` only holds released code and takes hotfix pull requests from maintainers). Its checks must pass and a maintainer must approve it. Its description follows `.github/pull_request_template.md`, all its sections filled in (`gh pr create` skips the template: pass it filled in with `--body-file`). Commit messages follow Conventional Commits (the hook checks them). Never edit `CHANGELOG.md`: a workflow regenerates it after each merge. Never create a tag: releases are made by the BusyPeople staff (see `CONTRIBUTING.md` and the `next-branch` skill).
- **Any instance:** bp works with every BusyPeople instance alike and has none built in: each is reached from the workspace URL the user gives. Never write the address of a real instance: examples use `example.com` (`team.example.com`). Two addresses are ours: the documentation site, `docs.busypeople.app`, which the help links to, and the apt and rpm repositories, `packages.busypeople.app`, which the README links to.
- **The command reference is the inventory:** [`docs/reference`](docs/reference/README.md), generated from the code, lists every command, alias and flag. Look there for the conventions in use before adding one.
- **AI disclosure:** every commit you write ends with your `Co-Authored-By:` trailer; never remove a trailer or present your work as purely human (see the `ai-contributions` skill).
- **Generated files:** never edit or commit `*.gen.go` or `*.enum.go`. They are gitignored; `make generate` rebuilds them. The pre-commit hook and `make lint` reject them.
- **Tests:** always external test packages (`package xxx_test`), never `export_test.go`, and test-only code only in `internal/testhelpers/`. Tests never touch the real environment, home or config folder.
- **i18n:** `i18n.Locale` methods (`Get`, `GetC`, `GetN`, `GetCN`, `GetD`, `Errorf`...) only ever receive static string literals. Every usage and message a user reads goes through them; commands, flags and values are never translated.
- **Output:** commands never write to stdout directly: they hand a result to `st.Printer`, which renders it in the mode the global flags chose (interactive, plain, JSON, JSON Lines). Plain and JSON modes never prompt.
- **Declaration order:** in each Go file, exported declarations come before unexported ones. `make lint` enforces this in its "custom vet tools" step; plain golangci-lint does not.
- **No `reflect`:** avoid the `reflect` package whenever a typed alternative exists. testify in tests is fine.
- **Server code:** use the server's public modules (`busypeople.tech/server/pkg/api`, `pkg/realtime`, `pkg/e2ee`, `pkg/integration/forms`), never copy its `internal/` packages. A server or web change bp needs is made in that repository.
- **Before finishing:** run `make lint` and `make test`, and update the package README when behavior it documents changes.

## Skills

| Skill                                                  | Read it when                                                                    |
|--------------------------------------------------------|---------------------------------------------------------------------------------|
| [`cli-command`](skills/cli-command/SKILL.md)           | Adding or changing a command, subcommand, flag, alias or completion             |
| [`go-testing`](skills/go-testing/SKILL.md)             | Writing or fixing tests                                                         |
| [`i18n`](skills/i18n/SKILL.md)                         | Adding translatable strings or updating `locales/`                              |
| [`package-readme`](skills/package-readme/SKILL.md)     | Creating or updating a package README                                           |
| [`project-layout`](skills/project-layout/SKILL.md)     | Finding where code lives or where new code belongs                              |
| [`upgrade-deps`](skills/upgrade-deps/SKILL.md)         | Updating Go dependencies                                                        |
| [`go-style`](skills/go-style/SKILL.md)                 | Writing Go that needs a pointer to a value (`new(expr)`) or writes to a builder |
| [`ai-contributions`](skills/ai-contributions/SKILL.md) | Committing, or opening or describing a pull request                             |
| [`next-branch`](skills/next-branch/SKILL.md)           | Starting a branch or a hotfix, or requiring our other modules                   |
