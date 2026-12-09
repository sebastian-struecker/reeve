# Contributing to reeve

Thanks for helping. Bug reports, fixes, new stacks and new providers are
all welcome. For a larger change, open an issue first so we can agree on the
shape before you write it.

## Before you start

- Go, the version in `go.mod`.
- git 2.29 or later. This repository uses the SHA-256 object format,
  so commit IDs are 64 characters long. Some tools still assume SHA-1 and
  fail on it: `actions/checkout`, go-git and several IDE and desktop git
  clients. Plain `git` on the command line works.
- macOS or Linux; reeve doesn't run on Windows.
- Claude Code, optionally. With the `claude` CLI on your PATH,
  `make check` also validates the plugin and marketplace manifests; CI
  always does.

```sh
git clone https://github.com/sebastian-struecker/reeve.git
cd reeve
make check
```

## Making a change

1. Fork the repository and branch from `main`.
2. Read [AGENTS.md](AGENTS.md): it holds the build commands, the layout,
   the rules every change follows (layers, tests, comments) and the steps
   to add a stack or a provider. [ARCHITECTURE.md](ARCHITECTURE.md)
   says what each package owns.
3. Add or change tests with the code. End-to-end behaviour of the CLI is
   tested by the scripts in `cmd/reeve/testdata/script/`.
4. Run `make check`. It must be green: goimports, go vet, staticcheck,
   golangci-lint (complexity and loops, `.golangci.yml`), every test and
   the manifests. `make fmt` fixes the formatting.
5. Add a line under "Unreleased" in [CHANGELOG.md](CHANGELOG.md) when
   users would notice the change.
6. Open a pull request and fill in the template.

Tests never call the real Claude. While developing, never install the reeve
plugin or add its marketplace in your real `~/.claude/`; to try the
plugin with a real agent, run `claude --plugin-dir ./providers/claude/plugin`.

## Commit messages

- [Conventional Commits](https://www.conventionalcommits.org/):
  `type(scope): subject`, with `!` after the type or scope for a breaking
  change. The types are `feat`, `fix`, `docs`, `refactor`, `perf`,
  `test`, `build`, `ci`, `chore` and `revert`; the scope is optional and
  names the part, such as `done`, `hook` or `gitx`.
- The subject is short, in the imperative, starts lowercase and has no
  trailing period: `fix(hook): parse sed's arguments once`.
- A body that says why, when the subject doesn't: what was wrong, what
  changes for the user.
- One logical change per commit.

## Releases

A release is a pull request like any other, so `main` can stay protected.

1. On an up-to-date `main`, run `make release-pr VERSION=1.2.3`. It
   makes the branch `release/v1.2.3` with one commit: the plugin's
   version in `providers/claude/plugin/.claude-plugin/plugin.json` (Claude
   Code updates an installed plugin only when it changes), the
   "Unreleased" entries of `CHANGELOG.md` under `## 1.2.3`, and
   `Formula/reeve.rb` with the checksums of the archives this tree builds.
2. Push the branch and open a pull request. CI rebuilds the archives on
   Linux and fails if `Formula/reeve.rb` doesn't match them.
3. Merge it. The release workflow sees a plugin version without a tag,
   runs `make check`, rebuilds the archives and checks them against the
   formula once more, all with a read-only token. A second job, the only
   one that can write, then tags the merge commit and publishes the
   GitHub release with the changelog section as its notes. It runs no
   repo code and no npm package.

This works because the same tree always builds the same archives: the
toolchain `go.mod` names, no VCS stamp, and archives written by
`scripts/archive` with fixed times and owners. If the release job finds
a mismatch, nothing is tagged; run `make release-pr VERSION=1.2.3` again
on the current `main` and merge that pull request.

`main`'s protection needs: pull requests before merging, the `check`
jobs of the ci workflow as required status checks, and branches up to
date before merging, so the merge commit is the tree CI checked. The
release job never pushes to `main`.

## Code of conduct

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).
Report security problems as described in [SECURITY.md](SECURITY.md), not
in a public issue.
