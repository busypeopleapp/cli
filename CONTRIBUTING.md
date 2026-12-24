# Contributing

Thanks for helping with bp, the BusyPeople command line app. This guide covers setting up the project, the rules every change follows, and how a change gets merged.

By contributing, you agree that your contributions are licensed under the project's [MIT License](LICENSE.md).

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md). To report a security vulnerability, don't open an issue: follow the [security policy](SECURITY.md).

## Set up

You need:

- Go, at the version in [`go.mod`](go.mod) (the `go` line)
- GNU gettext (`msginit`, `msgmerge`, `msgattrib`, `msgfilter`, `msgfmt`), for the translation checks
- [ShellCheck](https://www.shellcheck.net), for the shell scripts
- [`gh`](https://cli.github.com), the GitHub CLI, to open pull requests from the terminal (optional)

Fork the [project](https://github.com/busypeopleapp/cli) on GitHub, then clone your fork and keep a link to the original, named `upstream`:

```sh
git clone https://github.com/<your username>/cli.git
cd cli
git remote add upstream https://github.com/busypeopleapp/cli.git
make prepare        # install the git hooks, fetch deps, generate code
go run ./cmd/bp --help
```

To try bp against a server, run a BusyPeople server locally (see its repository) or use any instance you have an account on.

## Make a change

Two branches are protected, and nobody commits or pushes to them directly:

- `next`, the default branch, gathers the changes of the next release: every pull request targets it;
- `main` holds released code only. The `Release` workflow moves it to the released commit of `next`; the only pull requests into `main` are hotfixes of the last release, made by maintainers.

Both start from the same first commit, and `main` stays on it until the first release.

Every change goes through a pull request to `next`, from a branch of your fork.

```sh
git fetch upstream
git switch -c my-change --no-track upstream/next
# ... edit, then check ...
make lint && make test
git commit -m "feat: add the thing"
git push -u origin my-change
```

Then open the pull request with `next` of `busypeopleapp/cli` as its base (the default). Leave "Allow edits by maintainers" checked, so that a maintainer can help on your branch.

Before opening the pull request:

- `make lint` and `make test` pass (`make checks` runs everything CI runs).
- Package READMEs are up to date with the behavior they document.
- If you added or changed translatable strings: `make i18n-update`, then complete the French translations in `locales/fr_FR/`.
- A new command follows the [`cli-command` skill](skills/cli-command/SKILL.md): an alias, translated usages, the output modes, completion, tests.

The code rules (tests in external packages, i18n calls with string literals only, declaration order, no `reflect`, output through the printer...) are in [`AGENTS.md`](AGENTS.md), with details per topic in [`skills/`](skills/). They apply to humans and AI agents alike.

## AI-assisted contributions

You may use AI tools (coding agents, assistants, code completion) to contribute: we use them ourselves and welcome what they help you build. We only ask that you say so.

- **Say it in the pull request.** Tick the matching box of the pull request template and name the tool and model.
- **Keep the attribution in your commits.** Keep the `Co-Authored-By:` trailer your tool adds (Claude Code, for example, adds `Co-Authored-By: Claude <noreply@anthropic.com>`), or add one yourself. The `commit-msg` hook keeps trailers.
- **You stay the author.** Read, understand and test every line before you open the pull request, and be ready to explain it in review. Only submit what you have the right to contribute under this project's MIT license: generated code must not copy code under another license.

Why: AI-written code fails in its own ways (plausible but wrong API calls, invented functions or options, missed edge cases, changes broader than asked), so knowing where it is tells the reviewer where to look harder. It also keeps the project's history honest, in the spirit of the transparency the EU AI Act asks for AI-generated content. A pull request whose AI assistance is obvious but undisclosed may be closed.

## Commit messages

Messages follow [Conventional Commits](https://www.conventionalcommits.org/): `type(scope1, scope2): description`, for example `fix(foundation): accept a task number without #`.

You don't need to get the scopes right: the `commit-msg` hook sets them from the files you staged, adding missing ones and removing unneeded ones, and tells you what it changed. The allowed scopes and the path mapping are in the [`commitmsg` README](cmd/githooks/commitmsg/README.md). A message that isn't a conventional commit, or names an unknown scope, is refused.

## Git hooks

`make prepare` (or `make install-hooks`) points git at the hooks in [`.git-templates/hooks`](.git-templates/hooks). They refuse:

- commits and pushes on `main` and `next`;
- generated files;
- edits to `CHANGELOG.md`;

and lint what you staged: Go code with `make go-lint`, translations with `make i18n-check`, shell scripts with `make shell-lint`, and dependency licenses with `make license-check` when `go.mod` or `go.sum` change. Details in the [`precommit` README](cmd/githooks/precommit/README.md).

## Review and merge

Every push to a pull request runs the `Checks` workflow ([`.github/workflows/checks.yml`](.github/workflows/checks.yml)): lint, tests on Linux, macOS and Windows, govulncheck and the builds of every platform. Lint also fails if formatting changed a tracked file, if the translation catalogs are out of date, or if a dependency's license is forbidden, restricted (GPL, AGPL) or unknown. The workflow also checks that the repository depends on our other repositories only through published versions ([`.github/scripts/check-dependencies.sh`](.github/scripts/check-dependencies.sh)): releases on `main`, and also versions of a commit of the server's `next` on `next`. The first pull request of a new contributor waits for a maintainer to approve its workflow run.

A pull request is merged by a maintainer, once a maintainer approved it and its checks succeed. It lands on `next` as one squashed commit, titled after the pull request: give it a conventional commit title (`feat(foundation): ...`), it appears in the changelog.

## Changelog

Never edit `CHANGELOG.md` by hand. The first release creates it; from then on, after each merge into `next`, the `Changelog` workflow regenerates it from the commit messages and commits it to `next` with `[skip ci]`.

## Releases

Releases are the responsibility of the BusyPeople staff. Contributors don't make them: don't create tags, change a version or write a changelog entry in a pull request. Your change ships with the next release after it's merged.

Maintainers never tag a release by hand either: the changelog at the tag would still list its changes under "Unreleased". Run the `Release` workflow with the new version instead. It releases `next`:

```sh
gh workflow run release.yml -f version=v1.2.3
```

It writes the changelog with that version's section, commits it to `next` (`docs(documentation): changelog of v1.2.3`), fast-forwards `main` to that commit, then tags it. The tag runs GoReleaser ([`packaging/goreleaser.yaml`](packaging/goreleaser.yaml)), which builds, signs and publishes the binaries, the packages and the GitHub release. A release from `next` refuses to run while `main` has commits `next` lacks.

A hotfix of the last release starts from `main`: branch from it (`git switch -c hotfix/my-fix --no-track upstream/main`), open a pull request to `main`, merge it, then release from `main` (`gh workflow run release.yml -f version=v1.2.4 -f from=main`). The workflow then merges `main` back into `next` itself, with a merge commit; `next` keeps its own `CHANGELOG.md`, which the `Changelog` workflow regenerates.

If that merge conflicts, the `Release` run fails after the release is out, and lists the files in conflict. An organization admin, whom the protection of `next` lets through, then merges by hand (`--no-verify` skips the hooks, which refuse commits and pushes on `next`):

```sh
git fetch upstream
git switch -c merge-main --no-track upstream/next
git merge --no-ff --no-commit upstream/main
git checkout HEAD -- CHANGELOG.md
# ... resolve the other conflicts, git add them, then ...
git commit --no-verify -m "chore: merge v1.2.4 back into next"
git push --no-verify upstream HEAD:next
```

It must stay a merge commit: squashed, it would stop `main` from moving to `next` at the next release. If a run stopped for another reason, run it again with the same inputs: it goes on from where it stopped.

## Dependencies and third-party code

- Our own modules (`busypeople.tech/*`) are used at an exact published version: a release, or a commit of their `next` branch, which a release refuses. See the [`next-branch` skill](skills/next-branch/SKILL.md).
- New Go dependencies must pass `make license-check`: permissive (MIT, BSD, Apache-2.0...) and reciprocal (MPL-2.0) licenses are fine; GPL, AGPL and unlicensed modules are not.
- To upgrade dependencies, follow the [`upgrade-deps` skill](skills/upgrade-deps/SKILL.md).
