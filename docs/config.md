# Configuration

reeve reads `.reeve/config.yaml` from `main`, not from the branch it
checks, so a branch's edits to it wait until the merge. The one exception
is a line a branch adds to `commands:`, which runs at once, after main's
([stacks](stacks.md#checks)). `reeve init` writes the file; an unknown
key is an error.

```yaml
version: 1
providers: [claude]
level: standard
commits: conventional
commands:
  test:
    - go test ./...
    - dir: web
      run: npm run test
  lint: [go vet ./..., {dir: web, run: npm run lint}]
  audit: govulncheck ./...
  format_check: test -z "$(gofmt -l {file})"
tests: ['**/*_test.go', '**/*.{test,spec}.{js,ts}']
bare:
  go build: Use `reeve test` instead.
reviewers:
  - id: opus
    run: claude -p --model opus --tools Read,Grep,Glob
    lens: general
```

## Keys

| Key             | What it sets |
| --------------- | ------------ |
| `version`       | The config format, `1`. reeve reads only this version. |
| `providers`     | The agent tools whose plugins this repo uses. |
| `level`         | `standard` (the default) or `strict`; see below. |
| `commits`       | How reeve words the commits it makes: `conventional` or `plain`. |
| `approvals`     | `ask` (the default) or `off`; see [What a branch may change](#what-a-branch-may-change). |
| `commands`      | The checks below. |
| `tests`         | Your test files, as globs from the repo root; see [stacks.md](stacks.md#test-files). |
| `bare`          | Commands the agent must not run (`go build` blocks `go build ./...`), each with what to use instead. |
| `reviewers`     | Who reviews in `reeve done`; see [Reviewers](#reviewers). |

`commands`:

| Key            | Runs |
| -------------- | ---- |
| `test`, `lint`, `audit` | One line or a list. A line is a shell command run from the repo root, or `{dir: <folder>, run: <command>}` to run it in a folder. Without `test` or `lint`, drift says so. [stacks.md](stacks.md#checks) says when each runs. |
| `format_check` | After each edit of a file, `{file}` its path. A non-zero exit is reported to the agent. It is stopped after 5 seconds: you are told, and the session skips it from then on. Keep it quick (the formatter's own binary, not a launcher like `npx`). |

## Levels

| Level      | Reviewers                         | Approvals                                  | Dependency audit blocks            |
| ---------- | --------------------------------- | ------------------------------------------ | ---------------------------------- |
| `standard` | the reviewers                     | [what a branch may change](#what-a-branch-may-change) | when a dependency file changed     |
| `strict`   | the reviewers plus a breaker lens | the same, and declining a `high` finding   | always                             |

At `strict`, an agent that declines a `high` finding (answers it with a
reason, not `fixed`) needs your approval on the terminal before the push.

Guards, lint, tests and the secrets scan run at every level.

## Reviewers

A repo that sets no `reviewers:` gets the default reviewers of every
listed provider. With no provider there are none, and `reeve done` stops
until you set some. `reviewers: []` turns review off.

A reviewer is any command. `reeve done` runs each in a throwaway checkout of
the branch, with `REEVE_REVIEWER=1` set and the review brief on stdin. The
brief says what changed and ends with the answer it expects: a JSON array
on stdout, `[]` for none.

```json
[{"severity": "high", "kind": "missing-error-check", "file": "api/save.go",
  "line": 12, "title": "one line", "detail": "what, why, how to fix"}]
```

A reviewer that changes files fails the review. `lens` is `general` or
`breaker` (looks for ways to break the change).

The brief also says what the session's task type asks, each with a finding
kind:

| Type | The general lens checks |
|---|---|
| `feature` | tests cover the new behaviour (`untested-behaviour`); the change stays in scope (`out-of-scope-change`) |
| `fix` | a test reproduces the bug (`missing-regression-test`); the fix addresses the cause (`symptom-fix`) |
| `chore` | behaviour stays the same (`behaviour-change`); no test is weakened (`weakened-test`) |

On a fix, the breaker starts from the bug the fix targets. When the change
edits a dependency file, the general lens also checks each dependency it
adds, and reports one (`new-dependency`) when the change doesn't need it or
the repo already has something that does the same job.

Each finding blocks the push until it has an answer:
`reeve answer <id> fixed` or `reeve answer <id> "why not"`. The next
review sees the reason and raises the finding again if it doesn't hold.

After a push with declined findings, `reeve done` prints a Markdown list of
them, each with its reason, for the pull request's description, and keeps it
in `.git/reeve/declined-<branch>.md` (for `gh pr create --body-file`), so
whoever reviews the pull request sees what the agent chose not to fix.

## What a branch may change

A branch can't loosen the rules it is checked against, so `reeve done` asks
you before a branch:

- drops or changes a line that `main`'s `commands:` sets;
- drops a glob from `main`'s `tests:`;
- changes a file one of those lines runs: the Makefile or justfile in
  its folder, its `package.json` scripts, or a script file it names;
- lowers `level`, or sets `approvals: off`;
- deletes a test file `main` has, or renames it to a path that isn't a
  test file (one `main`'s `tests:` globs match).

Adding a line, a glob or a path asks nothing. An added `commands:` line
runs on the branch straight away, unless the branch also drops or changes
one of main's lines in that slot (other than one whose folder it deleted);
an added glob counts once merged. Other
edits under `.reeve/` (reviewers, providers) ask nothing; the reviewers see
them in the diff like any other change.

An added line can't skip or soften one of main's, but it runs with the same
reach as the branch's tests: like them, it could change the tree main's
lines check. The reviewers see it in the diff.

With `approvals: off` on `main`, `reeve done` asks none of these: each
becomes a note in the report, and the hook no longer blocks deleting a
test file. A branch that turns approvals off is itself asked about, as
lowering `level` is. Declining a `high` finding at `strict` is still
asked.

## Secrets scan

`reeve check` and `reeve done` scan the lines a branch adds, in every file
it adds or changes, for private keys, cloud and API tokens and JWTs: their
documented prefixes, so false alarms are rare. `reeve check` reads the
index and the working tree (an untracked file whole), so the pre-commit
hook stops a commit with a hit; `reeve done` reads the branch against `main` and runs
the scan first, so a hit stops the run before any reviewer sees the code.

A binary file, a Git LFS pointer, a file over 8 MiB or anything that isn't
a regular file isn't scanned; the step names it and still passes.

A hit fails the step until it is redacted. If it is a false positive, run
`reeve done` on a terminal: it lists the hits and asks whether to pass them
for that run. Nothing is stored, so the next run scans and asks again. An
agent can't answer that question.
