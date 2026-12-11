# Configuration

reeve reads `.reeve/config.yaml` from `main`, not from the branch it
checks, so a branch's edits to it wait until the merge. The one exception
is a line a branch adds to `commands:`, which runs at once, after main's
([stacks](stacks.md#checks)). `reeve init` writes the file; an unknown
key is an error.

```yaml
version: 1
providers: [claude]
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
| `setup` | Lines like the checks'; `reeve start` runs them in each new worktree, such as installing dependencies ([stacks.md](stacks.md#setup)). |
| `format_check` | After each edit of a file, `{file}` its path. A non-zero exit is reported to the agent. It is stopped after 5 seconds: you are told, and the session skips it from then on. Keep it quick (the formatter's own binary, not a launcher like `npx`). |

## Reviewers

A repo that sets no `reviewers:` gets the default reviewers of every
listed provider. With no provider there are none, and `reeve done` stops
until you set some. `reviewers: []` turns review off.

A reviewer is any command. `reeve done` runs each in a throwaway checkout of
the branch, with `REEVE_REVIEWER=1` set and the review brief on stdin. The
brief says what changed and ends with the answer it expects: a JSON array
on stdout, `[]` for none.

```json
[{"severity": "high", "kind": "error-handling", "file": "api/save.go",
  "line": 12, "title": "one line", "detail": "what, why, how to fix"}]
```

A reviewer that changes files fails the review. `lens` is `general` or
`breaker` (looks for ways to break the change). No reviewer is a breaker
by default; since `reviewers:` replaces the providers' list, a repo that
wants one lists both:

```yaml
reviewers:
  - id: opus
    run: claude -p --model opus --tools Read,Grep,Glob --strict-mcp-config --setting-sources user --no-session-persistence
    lens: general
  - id: breaker
    run: claude -p --model opus --tools Read,Grep,Glob --strict-mcp-config --setting-sources user --no-session-persistence
    lens: breaker
```

The brief also says what the session's task type asks, each with a finding
kind:

| Type | The general lens checks |
|---|---|
| `feature` | tests cover the new behaviour (`untested-behaviour`); the change stays in scope (`out-of-scope-change`) |
| `fix` | a test reproduces the bug (`missing-regression-test`); the fix addresses the cause (`symptom-fix`) |
| `chore` | behaviour stays the same (`behaviour-change`); no test is weakened (`weak-test`) |

On a fix, the breaker starts from the bug the fix targets. When the change
edits a dependency file, the general lens also checks each dependency it
adds, and reports one (`new-dependency`) when the change doesn't need it or
the repo already has something that does the same job.

A finding's kind comes from a fixed list the brief gives the reviewers, so
the same problem gets the same kind on every branch: `bug`,
`race-condition`, `error-handling`, `security`, `performance`,
`resource-leak`, `untested-behaviour`, `weak-test`,
`missing-regression-test`, `flaky-test`, `timing-hack`, `workaround`,
`unclear-code`, `comment-noise`, `stale-doc`, `convention`,
`out-of-scope-change`, `spec-drift`, `behaviour-change`, `symptom-fix`,
`new-dependency` and `other`. reeve maps a few common variants (such as
`missing-error-check`) to their kind, and any other kind to `other`.

Each finding blocks the push until it has an answer:
`reeve answer <id> fixed` or `reeve answer <id> "why not"`. The next
review sees each earlier finding with its id and answer. When an answer
doesn't hold, the reviewer raises that finding again by its id
(`"again": "<id>"`): it keeps the id, takes the new text, loses its answer,
and shows the answer it was raised against, so one problem stays one
finding however often it comes back.

After a push with declined findings, `reeve done` prints a Markdown list of
them, each with its reason, for the pull request's description, and keeps it
in `.git/reeve/declined-<branch>.md` (for `gh pr create --body-file`), so
whoever reviews the pull request sees what the agent chose not to fix.

## What a branch may change

A branch can't loosen the rules it is checked against, so `reeve done` asks
you before a branch:

- drops or changes a line that `main`'s `commands:` sets, its `dir:`
  included;
- drops a glob from `main`'s `tests:`;
- changes a file one of those lines runs: the Makefile or justfile in
  its folder, its `package.json` scripts, or a script file it names
  ([stacks.md](stacks.md#approval) says how reeve finds them);
- drops or changes a reviewer `main` has (its `run` or `lens`), counting
  the providers' defaults when the branch sets no `reviewers:`;
- sets `approvals: off`;
- deletes a test file `main` has, or renames it to a path that isn't a
  test file (one `main`'s `tests:` globs match).

Adding a line, a glob, a path or a reviewer asks nothing. An added `commands:` line
runs on the branch straight away, unless the branch also drops or changes
one of main's lines in that slot (other than one whose folder it deleted);
an added glob counts once merged. Other edits under `.reeve/` ask
nothing; the reviewers see them in the diff like any other change.

An added line can't skip or soften one of main's, but it runs with the same
reach as the branch's tests: like them, it could change the tree main's
lines check. The reviewers see it in the diff.

With `approvals: off` on `main`, `reeve done` asks none of these: each
becomes a note in the report, and the hook no longer blocks deleting a
test file. A branch that turns approvals off is itself asked about. A
possible secret still fails the run (see [Secrets scan](#secrets-scan)).

### Approving

`reeve done` doesn't ask on the terminal. It prints `Needs you: …` and
the command to run, `reeve approve <branch>`, which you run in your
terminal from the main checkout or any of its worktrees. That command runs
no check: it shows what the last `reeve done` left waiting, asks one y/N,
and keeps the yes in `.git/reeve/`, out of the agent's reach. An agent's
`reeve done` waits for it until 3 minutes before the agent's own timeout
for the command (7 minutes in Claude Code) and then pushes, unless the
branch moved meanwhile. Past that, or when you run `reeve done` yourself,
it exits 3 and the next `reeve done` pushes.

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
`reeve approve --test-delete <path> <branch>`. The path may also be a
folder, a quoted glob or `.` for the whole repo, and the flag repeats, so
moving a whole folder of tests takes one approval: `reeve approve
--test-delete src/entry --test-delete 'lib/**/*.int.test.ts' <branch>`
shows every test file main has there and asks once. A path with brackets,
such as `app/[id]`, names that folder and is also read as a glob. Once you
approve it, the guard lets the deletion through and `reeve done` doesn't
ask about it again, unless main changes the file meanwhile.

## Secrets scan

`reeve check` and `reeve done` scan the lines a branch adds, in every file
it adds or changes, for private keys, cloud and API tokens and JWTs: their
documented prefixes, so false alarms are rare. `reeve check` reads the
index and the working tree (an untracked file whole), so the pre-commit
hook stops a commit with a hit; `reeve done` reads the branch against `main` and runs
the scan first, so a hit stops the run before any reviewer sees the code.

A binary file, a Git LFS pointer, a file over 8 MiB or anything that isn't
a regular file isn't scanned; the step names it and still passes.

A hit fails the step, and the run, until it is redacted. If it is a false
positive, approve it with `reeve approve <branch>`; the next `reeve done`
passes it; `reeve done` doesn't wait for this approval. The approval holds for that line in
that file, wherever it moves, and not for another. An agent can't approve.
