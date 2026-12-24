---
name: next-branch
description: How the branches next and main work in this repository. Covers branching from next and opening pull requests into it, what a merge does, hotfixes from main, how a release moves main, and which versions of BusyPeople's other Go modules each branch accepts. Use when starting a branch, choosing a pull request's base, preparing a hotfix or a release, or adding or changing a dependency on a busypeople.tech module.
---

# The next branch

`next`, the default branch, gathers the next release. `main` only holds released code. Nobody commits or pushes to either: every change is a pull request. Until the first release, `main` stays on the first commit. The details are in [`CONTRIBUTING.md`](../../CONTRIBUTING.md) ("Review and merge", "Releases").

| To                      | Branch from | Pull request into |
|-------------------------|-------------|-------------------|
| Change anything         | `next`      | `next`            |
| Fix the current release | `main`      | `main`            |

```sh
git fetch upstream
git switch -c my-change --no-track upstream/next
```

(`origin` instead of `upstream` in a clone of the project itself.)

## What a merge does

A pull request lands on `next` as one squashed commit. The `Changelog` workflow then updates `CHANGELOG.md`. Nothing is built or released.

## Releases and hotfixes

Maintainers only: never create a tag or run these on your own.

- **Release:** the `Release` workflow, from `next`, writes the changelog, moves `main` to that commit and tags it.
- **Hotfix:** merged into `main`, then released from `main`. The workflow merges `main` back into `next`, as a merge commit. A run that stopped halfway is run again with the same inputs. While `next` lacks a commit of `main`, it can't be released.

## Dependencies on our other repositories

`.github/scripts/check-dependencies.sh` checks them on each pull request, and again at each release:

| Version                                                          | Into `next` | Into `main`, releases |
|------------------------------------------------------------------|-------------|-----------------------|
| A release: `v1.2.3`                                              | yes         | yes                   |
| A commit of its `next`: `v1.2.4-0.20261222075735-e94dc9257bb7`   | yes         | no                    |
| A pre-release or a commit of another branch                      | no          | no                    |
| `replace` of one of our modules, or by a folder outside the repo | no          | no                    |

So before a release, move each dependency on a commit to the release that contains it. To try a local copy of another repository, use a `replace` without committing it.
