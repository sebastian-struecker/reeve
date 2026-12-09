# Stacks and checks

reeve runs the checks your repo sets in `commands:` in
`.reeve/config.yaml`: plain shell lines, which it never guesses. A stack is
a kind of project reeve recognises (Go, Node, Python and so on); it uses
them for three things: `reeve init` suggests commands and test file
globs from them, and they name your dependency files.

## Recognised stacks

| Stack           | Recognised by                                 | Suggests                             |
| --------------- | --------------------------------------------- | ------------------------------------ |
| Go              | `go.mod`                                      | test, lint, audit (govulncheck)      |
| Gradle          | `build.gradle(.kts)`, `settings.gradle(.kts)` | test, lint                           |
| Maven           | `pom.xml`                                     | test                                 |
| Python          | `pyproject.toml`                              | test, lint, audit (pip-audit)        |
| Swift           | `Package.swift`                               | test, lint                           |
| Node/TypeScript | `package.json`                                | test, lint, audit                    |
| Make            | `Makefile`                                    | its test, lint and audit targets     |
| Docker          | `Dockerfile`                                  | lint (hadolint)                      |
| Ruby            | `Gemfile`                                     | the folder's entry points only       |
| Rust            | `Cargo.toml`                                  | the folder's entry points only       |
| PHP             | `composer.json`                               | the folder's entry points only       |

reeve has no commands of its own for Ruby, Rust and PHP: `reeve init`
offers only the folder's Makefile or justfile targets and `scripts/<slot>`,
and writes their test file globs.

## Where reeve looks

At the repo root and in each top-level folder that isn't hidden, ignored
by git, `node_modules`, `vendor`, `testdata` or `buildSrc`.

## Suggestions

On a terminal, `reeve init` offers each recognised stack's top command
per slot and writes the ones you take into `commands:`. A folder's
command is written with its `dir:`. The project's own entry points come
first (Makefile and justfile targets, `scripts/<slot>`), then reeve's
command for the stack; a line an earlier stack already offered isn't
offered again. A workspace root's `npm run test` may already run a
member's tests; say no to the member's line then.

```
$ reeve init
…
reeve done runs the commands in config.yaml's commands:; reeve suggests:
  go (go.mod): test: make test; lint: go vet ./...; audit: govulncheck ./...
Add these to commands:? [Y/n]
  node@web (web/package.json): test: npm run test
Add these to commands:? [Y/n] n
```

```yaml
commands:
  test:
    - make test
  lint:
    - go vet ./...
  audit:
    - govulncheck ./...
tests:
  - '**/*_test.go'
  - '**/*.{test,spec}.{js,jsx,ts,tsx,mjs,cjs,mts,cts}'
  - '**/__tests__/**'
```

Without a terminal, `reeve init` writes no commands and prints the
suggestions instead. It writes the recognised stacks' test file globs
to `tests:` either way. Every line is the repo's; edit them freely.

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

## Test files

`tests:` lists your test files as globs from the repo root. `reeve init`
writes the recognised stacks' globs (`**/*_test.go` for Go,
`**/*.{test,spec}.{js,ts,…}` and `**/__tests__/**` for Node); add or
remove globs freely. A glob that matches files of many kinds (`**`,
`**/*.*`) is refused. An agent deleting a test file that `main` has, or
renaming it to a path that isn't a test, needs your yes. Without
`tests:`, or while main's config doesn't load, no file counts as a test.

## Approval

`reeve done` waits for your approval, as it does for a deleted test file
or a possible secret, when a branch weakens one of main's checks:

- drops or changes a line main's `commands:` sets, its `dir:` included
  (a new line asks nothing);
- drops a glob from main's `tests:` (a new glob asks nothing);
- changes a file one of main's lines runs: main's `make test` runs the
  branch's Makefile, so an edit to the Makefile, justfile or
  `package.json` in the line's folder (its `dir:`, or the root), or to a
  script file the line names, asks first. A new dependency in
  `package.json` asks nothing. Only `dir:` sets the folder: in
  `run: cd web && npm test` reeve looks at the root's files, so write
  `{dir: web, run: npm test}` instead.

It doesn't ask on the terminal. It prints `Needs you: …` and the
command to run, `reeve approve <branch>`, which you run in your terminal
from the main checkout or any of its worktrees. That command runs no check: it shows what the
last `reeve done` left waiting, asks one y/N, and keeps the yes in
`.git/reeve/`, out of the agent's reach. An agent's `reeve done` waits for
it until 3 minutes before the agent's own timeout for the command (7
minutes in Claude Code) and then pushes, unless the branch moved meanwhile.
Past that, or when you run `reeve done` yourself, it exits 3 and the next
`reeve done` pushes.

Each approval holds for exactly what you saw: the content of the edited
file a check runs, the dropped line or glob, the reviewer's new `run`
line, the deleted test file, the line a possible secret is on. The rest of
the branch can still change; a change to what you approved asks again.
`reeve approve` refuses when the branch has moved since that `reeve done`,
so what it shows is what the branch holds.

A run that fails for another reason, a finding say, names what the push
will also need, so you can approve it while the agent works.

A test file the agent wants to delete can be approved before it does:
the guard stops the agent and names
`reeve approve --test-delete <path> <branch>`. Once you approve it, the
guard lets the deletion through and `reeve done` doesn't ask about it
again, unless main changes the file meanwhile.

## Adding a stack

reeve's stacks are data in [stacks/](../stacks/); a repo can't add its
own. [stacks/README.md](../stacks/README.md) describes the format for
contributors.
