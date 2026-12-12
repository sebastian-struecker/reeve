# Stacks and checks

reeve runs the checks your repo sets in `commands:` in
`.reeve/config.yaml`: plain shell lines, which it never guesses. A stack is
a kind of project reeve recognises (Go, Node, Python and so on); it uses
them for four things: `reeve init` writes their test file globs, they
name your dependency files and the folders `reeve clean` may delete with
a merged worktree, and `reeve commands` wants a test and a lint line
where it finds one.

## Recognised stacks

| Stack           | Recognised by                                 | Test files                                      |
| --------------- | --------------------------------------------- | ----------------------------------------------- |
| Go              | `go.mod`                                      | `**/*_test.go`                                  |
| Gradle          | `build.gradle(.kts)`, `settings.gradle(.kts)` | `**/src/test/**`, `**/src/*Test/**`             |
| Maven           | `pom.xml`                                     | `**/src/test/**`, `**/src/*Test/**`             |
| Python          | `pyproject.toml`                              | `**/test_*.py`, `**/*_test.py`                  |
| Swift           | `Package.swift`                               | `**/Tests/**/*.swift`                           |
| Node/TypeScript | `package.json`                                | `**/*.{test,spec}.{js,ts,…}`, `**/__tests__/**` |
| Make            | `Makefile`                                    |                                                 |
| Docker          | `Dockerfile`                                  |                                                 |
| Ruby            | `Gemfile`                                     | `**/*_spec.rb`, `**/*_test.rb`                  |
| Rust            | `Cargo.toml`                                  | `**/tests/**/*.rs`                              |
| PHP             | `composer.json`                               | `**/*Test.php`                                  |

## Where reeve looks

At the repo root and in each top-level folder that isn't hidden, ignored
by git, `node_modules`, `vendor`, `testdata` or `buildSrc`. A stack in a
folder is named `<stack>@<folder>` (`node@web`).

## Writing the commands

`reeve init` writes an empty `commands:` and the recognised stacks' test
file globs, and names the stacks it found:

```
$ reeve init
reeve is set up in this repo.
  created  .reeve/config.yaml
  …
  stacks   go (go.mod), node@web (web/package.json)
  tests    **/*_test.go, **/*.{test,spec}.{js,jsx,ts,tsx,mjs,cjs,mts,cts}, **/__tests__/**
```

Fill `commands:` yourself, or have an agent draft it. Every line is the
repo's; edit them freely.

### Have an agent draft them

An agent that reads the repo's CI workflows, Makefile and scripts finds
the lines the repo already runs, whether reeve recognises its stacks or
not. The Claude Code plugin's `commands` skill (`/reeve:commands`) does this;
any agent can do the same with `reeve commands`, which reads a draft on
stdin, a `commands:` block with the slots it drafts:

```sh
reeve commands --write <<'EOF'
commands:
  lint: make lint
  test:
    - go test ./...
    - {dir: web, run: npm test}
EOF
```

Where reeve recognises a stack, the draft needs a test line and a lint
line, counting the config's own, or nothing runs. reeve then runs each
line of the draft and of the slots it leaves out once, setup first, in a
temporary worktree of the last commit: a line passes when it exits 0, and
a lint line only when it leaves the tree as it was. An audit that finds
something still passes, since its advisories change outside the repo; one
whose tool can't run doesn't. It answers in JSON, line by line (`ok` or
`failed`, with the reason and the end of the output), and exits 0 only
when every line passed. `--timeout` (10m) limits each line.

With `--write`, once every line passes, it sets the draft's slots in the
working tree's `.reeve/config.yaml`, keeping its other keys, comments,
`format_check` and the slots the draft leaves out; to remove one, edit
the file. A draft without lines is refused. Ctrl-C stops the run and
writes nothing, and so does an edit to `commands:` made while the lines
ran: run it again. It never commits: you read the diff and commit it on
main, as after `reeve init`. That commit is the gate; the agent's run
only shows that the lines work.

## Checks

A check is a line in one of three slots: `test`, `lint` or `audit`. A
slot holds one line or a list. A line is a shell command, run from the
repo root, or a `dir:` and a `run:`, run in that folder. Each runs with
`sh -c`, as its own step, named `<slot> (<line>)` or
`<slot> (<dir>: <line>)`:

```yaml
commands:
  test:
    - go test ./...
    - dir: web
      run: npm test
    - ./scripts/e2e.sh
  lint: make lint
```

A `dir:` is a folder inside the repo, written as a plain relative path
(`web`, `services/api`).

The slot decides when a check runs and whether it blocks:

| Slot | Runs in `reeve done` | Blocks the push | Skipped on a rerun of a tree it passed on | The agent runs it with |
| ------- | ------------------------------- | ------------------------------------------------------- | ---------------------------------- | ------------- |
| `lint`  | first, before any reviewer starts | when it fails | yes | `reeve lint` |
| `test`  | beside the reviewers, once lint and audit passed | when it fails | yes | `reeve test` |
| `audit` | after lint, before any reviewer starts | when it fails and the branch changed a dependency file | no: advisories change outside the repo | `reeve audit` |

- **A missing tool** fails its step, like any other failure: install it
  or change the line.
- **Audits** check dependencies against advisories outside the repo, so
  a failure blocks only when the branch changed a dependency file (any
  recognised stack's: `go.sum`, `package-lock.json`, …). Otherwise it
  shows as "not blocking".
- **A rerun on the same tree.** A `test` or `lint` step that passed on
  the commit's tree doesn't run again in `reeve done` ("passed on this
  tree before"), so answering findings or approving costs no second test
  run. Audits always run.

`reeve test`, `reeve lint` and `reeve audit` run every line of their
slot; extra arguments go to the end of the line when the slot has
exactly one (so to the last command of `a && b`).

Like the rest of the config, `commands:` is read from `main`, but a line
a branch adds runs too, so a repo's first branch is checked with the
commands it sets up. `reeve done`, `reeve check` (the pre-commit hook),
`reeve test`, `reeve lint` and `reeve audit` run it after main's, marked
"added on this branch"; `reeve check` reads the uncommitted file. When the
branch drops or changes one of main's lines in a slot, that slot's added
lines wait for the merge too, `reeve done` asks you about the change, and
the report says which lines wait. A line dropped because the branch
deleted its folder holds nothing back. Extra arguments go to main's
lines; the branch's sit out, unless main has none.

A line of main's whose folder the branch removed (`dir: web`, with `web/`
deleted) is skipped, and neither dropping that line nor the files it ran
ask anything. A `dir:` that main doesn't have either fails its step, as
does an added line whose folder is missing. `reeve done` fails its
`branch config` step when the branch's own `.reeve/config.yaml` doesn't
load; `reeve check`, `reeve test`, `reeve lint` and `reeve audit` warn and
run main's lines only.

## Setup

A new worktree is a fresh checkout: what git ignores, such as
`node_modules` or `.venv`, isn't there. `reeve start` runs
`commands.setup` in each new worktree, each line in its `dir:`, and
`reeve setup` runs it again in the worktree you are in (after a rebase
changed a lockfile, say).

```yaml
commands:
  setup:
    - pnpm install --frozen-lockfile     # the workspace, at the root
    - {dir: tools, run: npm ci}          # a folder with its own lockfile
```

`reeve start` shows the end of a failing line's output and keeps the full
output in `.git/reeve/setup-<branch>.log`. A failing line doesn't stop the
others, Ctrl-C does, and the session is made either way. Setup isn't a
check: `reeve done` doesn't run it, and a branch may change it without
your approval.

Install from the lockfile without rewriting it (`npm ci`,
`pnpm install --frozen-lockfile`, `uv sync --frozen`,
`composer install --no-interaction`). In a monorepo, a folder with its
own lockfile installs in that folder; a workspace (`pnpm-workspace.yaml`,
`"workspaces"` in `package.json`, `[tool.uv.workspace]`) installs once,
at the root. Stacks that fetch their dependencies when they build need no
line.

## Test files

`tests:` lists your test files as globs from the repo root. `reeve init`
writes the recognised stacks' globs (`**/*_test.go` for Go,
`**/*.{test,spec}.{js,ts,…}` and `**/__tests__/**` for Node); add or
remove globs freely. A glob that matches files of many kinds (`**`,
`**/*.*`) is refused. An agent deleting a test file that `main` has, or
renaming it to a path that isn't a test, needs your yes. Without
`tests:`, or while main's config doesn't load, no file counts as a test.

## Approval

A branch that changes a file one of main's `commands:` lines runs needs
your approval ([What a branch may change](config.md#what-a-branch-may-change)
lists the rest). main's `make test` runs the branch's Makefile, so an edit
to the Makefile, justfile or `package.json` in the line's folder (its
`dir:`, or the root), or to a script file the line names, asks first. A
new dependency in `package.json` asks nothing. Only `dir:` sets the
folder: in `run: cd web && npm test` reeve looks at the root's files, so
write `{dir: web, run: npm test}` instead.

## Adding a stack

reeve's stacks are data in [stacks/](../stacks/); a repo can't add its
own. [stacks/README.md](../stacks/README.md) describes the format for
contributors.
