# reeve

[![ci](https://github.com/sebastian-struecker/reeve/actions/workflows/ci.yml/badge.svg)](https://github.com/sebastian-struecker/reeve/actions/workflows/ci.yml)
[![release](https://img.shields.io/github/v/release/sebastian-struecker/reeve)](https://github.com/sebastian-struecker/reeve/releases/latest)
[![license](https://img.shields.io/github/license/sebastian-struecker/reeve)](LICENSE)

reeve is the quality gate for coding agents. Agents write the code; reeve
decides whether it is good enough to push:

- **Guards** block what the agent must not do on its own, such as
  `git push`, skipping git hooks or deleting a test file, and say what to
  do instead.
- **`reeve done`** is how a session's work leaves the machine. It rebases,
  scans for secrets, runs the lint, the tests and the reviewers, and
  pushes once every review finding has an answer.

```mermaid
flowchart LR
    S["reeve start<br/>branch and worktree"] --> W["Agent works"]
    W <-->|every tool call| G["Guards"]
    W --> D["reeve done<br/>rebase, scan, lint, test, review"]
    D -->|findings to answer| W
    D -->|needs approval| H["You: reeve approve"]
    H --> W
    D -->|all clear| P["Push"]
```

## Why

An agent left to itself pushes code nobody reviewed, skips the git hook
in its way, and deletes the test that caught its bug; rules in an
instructions file fade as the session grows. reeve is one CLI that a thin
plugin calls on every tool call, with its rules read from `main`, where a
branch can't loosen them. The guards see the agent's shell, file and
search tools; others, such as an MCP server's, pass unchecked
([docs/hooks.md](docs/hooks.md)).

reeve guards one session: one agent, one task, one branch. It doesn't plan
work, schedule agents, watch CI or merge, and it isn't a sandbox. It is
young (0.x): commands and the config may change
([CHANGELOG.md](CHANGELOG.md)).

## Install

Requirements: macOS or Linux (amd64 or arm64), git, the repo's toolchain,
and [Claude Code](https://code.claude.com/docs) 2.1.275 or later for the
plugin; other tools work [without a plugin](docs/other-agents.md).

```sh
# into ~/.local (REEVE_PREFIX changes that):
curl -fsSL https://raw.githubusercontent.com/sebastian-struecker/reeve/main/install.sh | sh
# or with Homebrew:
brew tap sebastian-struecker/reeve https://github.com/sebastian-struecker/reeve
brew install sebastian-struecker/reeve/reeve
# or from a clone:
make install
```

Each install puts reeve's plugin beside the binary, in `share/reeve`, and
`reeve init` has Claude Code read the plugin from there. Upgrading reeve
(`brew upgrade reeve`, the install script again, or `make install`)
upgrades the plugin in every repo with it, from the next session on.

## Quickstart

```sh
cd your-repo                           # on main
reeve init --provider claude           # .reeve/, a .gitignore block, the plugin, git hooks
git add .reeve .gitignore && git commit -m "chore: set up reeve"
reeve start greet-name --type feature  # a branch and worktree for the task
```

`reeve start` prints the command that opens Claude Code in the new
worktree; an agent that runs it is told to move its session there instead
(Claude Code's EnterWorktree tool), and to leave it again with
ExitWorktree before it starts another session or runs `reeve clean`.
Several agents can work at once, each in its own session. A worktree that
another tool made, such as an app that runs several agents, becomes a
session with `reeve start --here --type <type>` in it; once merged,
`reeve clean` removes it like any other. When the work is ready, the
agent runs `reeve done`. It runs the checks the repo sets in `commands:`, plain
shell lines. `reeve init` writes the test file globs of the stacks it
recognises (Go, Node, Python, Gradle…); an agent drafts the commands from
the repo's CI and build files with `reeve commands` (in Claude Code,
`/reeve:commands`), reeve checks and runs each line before it writes them,
and you commit them ([docs/stacks.md](docs/stacks.md)):

```yaml
commands:
  test: go test ./...
  lint: go vet ./...
  audit: govulncheck ./...
tests: ['**/*_test.go']
```

```
$ reeve done
ok      rebase on main            0.1s
ok      remote                    0.3s  origin answers
ok      secrets scan              0.0s  3 files clean
ok      reviewers                 0.0s  1 ready
ok      test files                0.0s  none deleted
ok      lint (go vet ./...)       0.1s
ok      audit (govulncheck ./...)  0.9s
ok      review opus               0.0s  0 findings
ok      test (go test ./...)      2.4s
reeve done: the checks passed
ok      push                      0.4s  to origin
reeve done: pushed feature/greet-name to origin
```

A review finding blocks the push until the agent answers it
(`reeve answer <id> fixed`, or a reason). Deleting a test file `main`
has, or editing the file that holds your [decisions](docs/config.md#decisions),
needs you: the agent's run prints `Needs you: deleting 1 test file
to approve.` and waits a few minutes. You run `reeve approve <branch>` in your
terminal, from the main checkout or any worktree; it runs no check, only shows what
waits and asks y/N, and the waiting run pushes. If you don't get to it in
time, the run exits 3 and the agent's next `reeve done` pushes. A run that
fails for other reasons names what will need you too, so you can approve
while the agent fixes the rest. An approval holds for exactly what you saw:
a later change to it asks again. With `approvals: session` the agent asks
you in its own session instead, and you allow one command that says what
you approve ([docs/config.md](docs/config.md#approving-in-the-session)). The task type, `feature`, `fix` or
`chore`, tells the reviewers what to check: tests for a feature's new
behaviour, a test that reproduces the bug a fix fixes, unchanged
behaviour for a chore.

## Commands

| Command                                   | What it does                                                      |
| ----------------------------------------- | ----------------------------------------------------------------- |
| `reeve init`                              | Set reeve up in this repo, or add the git hooks to another clone. |
| `reeve start <slug> --type <type>`        | Start a session on its own branch and worktree.                   |
| `reeve start --here --type <type>`        | Make the branch of a worktree another tool made a session, in place. |
| `reeve done [--draft]`                    | Rebase, check, review, test and push.                             |
| `reeve answer <id> fixed\|"reason"`       | Answer a review finding.                                          |
| `reeve approve [--test-delete <path>]... [branch]` | Approve what a session's `reeve done` needs, or deleting test files beforehand: a file, folder or glob (human-only). With `--signed <file\|-> <branch>`, keep what an approver on `main` signed; no terminal needed. |
| `reeve pending [--json] [branch]`         | Print what waits for approval, for an approver to sign.           |
| `reeve status`, `reeve report [branch]`   | List sessions and how `reeve done` last ended; print its report.  |
| `reeve check`                             | Lint, secrets scan, drift.                                        |
| `reeve test`, `reeve lint`, `reeve audit` | Run the repo's commands for a slot.                               |
| `reeve setup`                             | Prepare this worktree, such as installing dependencies.           |
| `reeve commands [--write]`                | Run an agent's draft of `commands:` (stdin); write it once every line passed. |
| `reeve rules`                             | Print the rules the hooks inject, for agents without a plugin.    |
| `reeve clean`                             | Update main from the remote; remove the merged sessions.          |
| `reeve remove`                            | Take reeve out of this repo.                                      |

Drift is setup behind what this reeve expects, such as old git hooks or
no `commands.test`. Each command answers `--help`. Flags that skip a
step (`--skip-review`, `--skip-checks`, `--skip-tests`, `--force`,
`--no-git-hooks`) and `reeve remove` are for humans: reeve refuses them
to an agent.

## Configuration

`reeve init` writes `.reeve/config.yaml`, which reeve reads from `main`;
[docs/config.md](docs/config.md) describes every key, the reviewers too.

```yaml
version: 1
providers: [claude]
commands:
  test: go test ./...
  lint: go vet ./...
```

## Providers

| Provider    | `--provider` | Folder                                   |
| ----------- | ------------ | ---------------------------------------- |
| Claude Code | `claude`     | [`providers/claude/`](providers/claude/) |

`reeve init --provider` takes one, several joined with commas, or `none`,
and installs each plugin for this clone. In another clone of a repo
already set up, or to move a plugin to the one beside this reeve,
`reeve init --plugins` enables the plugins of the providers in
`.reeve/config.yaml`.

## Contributing

Issues and pull requests are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md)
and [AGENTS.md](AGENTS.md). Report security problems privately, as
[SECURITY.md](SECURITY.md) describes. reeve is MIT-licensed ([LICENSE](LICENSE)).
