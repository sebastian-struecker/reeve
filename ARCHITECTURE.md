# reeve architecture

Four layers. A package imports only from its own layer or below.

```mermaid
flowchart TD
    L4["4 · cmd/reeve"] --> L3["3 · flow, hook, slots, done, review, sync, draft"]
    L3 --> L2["2 · config, state, stacks, secrets"]
    L2 --> L1["1 · fsx, gitx, textx, event, providers, provider, runx"]
    L1 -->|only layer 1 starts programs| X(["git, claude, the repo's commands"])
```

| Layer | Package | Owns |
|---|---|---|
| 1 | `internal/fsx` | the small file-system checks used across reeve: is it a file or a folder, does it exist (following symlinks or not), its real path |
| 1 | `internal/gitx` | running `git`: a typed function for every git operation reeve needs (status, objects, history, worktrees, branches, rebase, push, commit, config); the runner is unexported, so no other package builds git arguments |
| 1 | `internal/textx` | the small text helpers used across reeve, such as choosing a plural or reading the flag names in a command line |
| 1 | `internal/event` | a hook call and reeve's answer in reeve's own terms, whatever agent tool sent it (whether an ask reaches a person, and the answer that asks) |
| 1 | `providers` | the agent tools reeve works with as data, `providers/<id>/provider.yaml` beside each tool's plugin (see [providers/README.md](providers/README.md)), embedded into the binary |
| 1 | `internal/provider` | loading and validating the providers, and their drivers: everything outside it and the drivers asks it instead of naming a tool |
| 1 | `internal/provider/claude` | Claude Code's driver: running `claude` (marketplace, plugin enable/disable, whether it is enabled) and the hook wire format (decoding payloads into `event.Call`, encoding `event.Result`, Claude's tool names) |
| 1 | `internal/runx` | running repo-configured commands: `sh -c`, signals, exit codes, shell quoting |
| 2 | `internal/config` | `.reeve/config.yaml` (one version, no migrations), defaults; `commands:` lines, the branch's own config |
| 2 | `internal/state` | paths under `.git/reeve/`, session state in git config, the sessions, the lock that keeps one `reeve done` at a time on a branch, temporary folders named by pid and removed when that pid is gone, size-capped append files (the hook's error log and config-warning marker); what waits for approval and the approvals, and what an agent may ask for in its session (`approvals: session`) and the hook's ticket for the call it asked about |
| 2 | `stacks` | the shipped stacks as data, `stacks/<id>/stack.yaml` (see [stacks/README.md](stacks/README.md)), embedded into the binary |
| 2 | `internal/stacks` | loading and validating the stacks; recognising them at each location, with their keys; their test globs, dependency files and rebuilt folders |
| 2 | `internal/secrets` | the secrets patterns and the scanner: text, the added lines of a diff, which content can't be scanned (binary, Git LFS) |
| 3 | `internal/flow` | `reeve init`, `start` (with the repo's setup in the new worktree), `status`, `clean`, `remove` |
| 3 | `internal/hook` | `reeve hook <event>` on an `event.Call`: guards, the PostToolUse format check, the rules at SessionStart; per provider (its session keys, a block reported after the call where the tool can't block); what `reeve rules` prints; the ask for `reeve approve --in-session`, and the approval kept once that call has run |
| 3 | `internal/slots` | the steps of `reeve test`, `reeve lint`, `reeve audit` and `reeve setup`, one per `commands:` line, run in its `dir:` or the repo root; an audit is not blocking unless the branch changed a dependency file |
| 3 | `internal/done` | `reeve done`: rebase, cheap stage (the secrets scan first, then test files, lint, audit), reviewers ∥ tests, answers, approvals (dropped or changed command lines, test globs and reviewers, changes to what the checks run or to its decisions, code against one the agent leaves, deleted test files, possible secrets) kept by what they approve, report; `reeve answer`, `reeve approve` (`--in-session` checks what it names; the hook keeps it), `reeve report` |
| 3 | `internal/review` | the reviewer brief, running reviewer `run:` lines (through `runx`), parsing and merging findings |
| 3 | `internal/sync` | keeping repo files in step: reeve's `.gitignore` block, the git hooks of `reeve init --git-hooks`, the drift check (shown by `reeve check` and done's report) |
| 3 | `internal/draft` | `reeve commands`: an agent's draft of `commands:`, laid over the config's other slots, checked against the floor (a test and a lint line where a stack is recognised), each line run once in a temporary worktree of HEAD, and written to the working tree's config, never committed |
| 4 | `cmd/reeve` | thin CLI: parses arguments, tells an agent's call from a human's (`REEVE_AGENT=1`, a provider's `agent_env` set, or its `agent_process` among reeve's parent processes) and refuses an agent the human-only flags and commands, calls layer 3; for `reeve hook` it reads and writes the provider's format through its driver (`--provider`, `claude` when not given) |

`internal/testbuild` (builds reeve for tests), `internal/testenv` (isolates a package's tests and builds their repos), `internal/providertest` (a fake second provider) and `internal/archtest` are test helpers, outside the layers. So is `scripts/archive`, which writes the release archives so that the same tree always gives the same bytes.

## Rules
- **Layers:** every package has a layer, and imports only go downward (or within a layer). Only layer 1 starts other programs. Non-test code never imports a test helper.
- **hook:** `hook` runs on every tool call: it imports only layers 1 and 2, and never reaches `flow`, `done`, `review` or `sync`, not even through another package.
- **The test:** `internal/archtest` checks these rules with `go list` in `make check`. It fails on an upward import, a forbidden `hook` import, an `os/exec` import outside layer 1 in non-test code, and a non-test function over 40 lines.

## reeve done

```mermaid
flowchart TD
    R["Rebase on main"] --> S["Secrets scan"]
    S --> C["In parallel: branch config, reviewers ready,<br/>test files, lint, audit"]
    S -->|hit| F1(["Exit 1"])
    C -->|a step fails| F1
    C --> RT["In parallel: reviewers, tests"]
    RT --> Q{"Every step passed and<br/>every finding answered?"}
    Q -->|no| F2(["Exit 1: the agent fixes or answers, then reruns"])
    Q -->|yes| Dr{"--draft?"}
    Dr -->|yes| N(["No push"])
    Dr -->|no| Ap{"Needs approval?"}
    Ap -->|yes, not approved yet| W{"You run reeve approve<br/>while an agent's run waits?"}
    W -->|no| E3(["Exit 3: you run reeve approve,<br/>then reeve done again"])
    W -->|yes| Pu
    Ap -->|no, or approved| Pu["Push"]
```

Every run ends by writing its report, which `reeve report` prints.

## Config versions and drift
- `config.yaml` has one format, version 1. reeve has no migrations: a file with another version is an error that names the version this reeve reads.
- Drift is a warning and never changes an exit code. The commands come from main (the settings reeve uses); the plugin setting and the `.gitignore` block from the checked working tree.
- Known limit: the hook doesn't show drift, since it may not import `sync`. `reeve check` and done's report do.

## Stacks
- Stacks are embedded into the binary, so the commands that read them never depend on finding an install folder.
- A repo can't add its own stacks: they only name what a repo holds (its test globs at `reeve init`, its dependency files, its rebuilt folders, and the stacks `reeve commands` wants a test and a lint line for). The commands are the repo's own, in `.reeve/config.yaml`.

When you add a package, add it to the layer table in `internal/archtest` and here.
