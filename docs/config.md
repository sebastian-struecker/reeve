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
| `approvals`     | `ask` (the default), `session` or `off`; see [What a branch may change](#what-a-branch-may-change) and [Approving in the session](#approving-in-the-session). |
| `commands`      | The checks below. |
| `tests`         | Your test files, as globs from the repo root; see [stacks.md](stacks.md#test-files). |
| `decisions`     | The files that hold what you decided for the repo, as paths, folders or globs from the repo root; see [Decisions](#decisions). |
| `bare`          | Commands the agent must not run (`go build` blocks `go build ./...`), each with what to use instead. |
| `reviewers`     | Who reviews in `reeve done`; see [Reviewers](#reviewers). |
| `approvers`     | Services whose signature approves what waits, each a `name` and an ed25519 public `key`; see [Approving from another device](#approving-from-another-device). |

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
`out-of-scope-change`, `spec-drift`, `against-decision`, `behaviour-change`, `symptom-fix`,
`new-dependency` and `other`. reeve maps a few common variants (such as
`missing-error-check`) to their kind, and any other kind to `other`.

Each finding blocks the push until it has an answer:
`reeve answer <id> fixed` or `reeve answer <id> "why not"` (for
`against-decision`, the "why not" goes to you; see [Decisions](#decisions)). The next
review sees each earlier finding with its id and answer. When an answer
doesn't hold, the reviewer raises that finding again by its id
(`"again": "<id>"`): it keeps the id, takes the new text, loses its answer,
and shows the answer it was raised against, so one problem stays one
finding however often it comes back.

After a push with declined findings, `reeve done` prints a Markdown list of
them, each with its reason, for the pull request's description, and keeps it
in `.git/reeve/declined-<branch>.md` (for `gh pr create --body-file`), so
whoever reviews the pull request sees what the agent chose not to fix.

## Decisions

Agents decide things while they work, and the ones that are hard to undo
should be yours. Keep them in a file, and name it in `decisions:` on
`main`, as paths, folders or globs from the repo root (a folder of ADRs
works too):

```yaml
decisions: [DECISIONS.md]
```

```markdown
## Storage

- SQLite, no server. Because: one user, one machine.
  Revisit when: a second user needs it.
```

- **Before and while it works**, the session's rules tell the agent to read
  the file, to ask you before a deep decision (one that is risky or
  expensive to undo after the merge) and stop until you answer, and to
  write down what you decided. These are instructions: reeve doesn't catch
  an agent that decides something deep and says nothing.
- **An edit to the file**, a new one, a deletion or a rename waits for you
  in `reeve done`. You approve the exact text, which `reeve approve` shows
  as a diff.
- **Code that goes against an entry** is a finding (`against-decision`) of
  the general lens. The agent can fix it. Its reason for leaving it waits
  for you like any other approval, and its `fixed` counts only once a
  review has seen the change and not raised the finding again.
- **When the file changes**, on `main` or on the branch, or `main`'s
  `decisions:` does, the next `reeve done` on a branch reviews the whole
  change again, not only what is new.

The name must match exactly: `DECISIONS.md` is the one at the root,
`**/DECISIONS.md` every one. A path with brackets (`app/[id]/RULES.md`)
counts both as written and as a glob. Without `reviewers:` nothing checks the code
against the file; edits to it still wait for you.

## What a branch may change

A branch can't loosen the rules it is checked against, so `reeve done` asks
you before a branch:

- drops or changes a line that `main`'s `commands:` sets, its `dir:`
  included;
- drops a glob from `main`'s `tests:`;
- edits, adds or deletes a file `main`'s `decisions:` names, or drops an
  entry from it;
- goes against one of those decisions, where the agent gives a reason
  instead of a fix;
- changes a file one of `main`'s lines runs: the Makefile or justfile in
  its folder, its `package.json` scripts, or a script file it names
  ([stacks.md](stacks.md#approval) says how reeve finds them);
- drops or changes a reviewer `main` has (its `run` or `lens`), counting
  the providers' defaults when the branch sets no `reviewers:`;
- sets `approvals: off`, or `session` where main asks;
- changes `approvers:` in any way: adds, removes or changes a key;
- deletes a test file `main` has, or renames it to a path that isn't a
  test file (one `main`'s `tests:` globs match).

Adding a line, a glob, a path or a reviewer asks nothing. An added `commands:` line
runs on the branch straight away, unless the branch also drops or changes
one of main's lines in that slot (other than one whose folder it deleted);
an added glob or `decisions:` entry counts once merged. Other edits under `.reeve/` ask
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

For an edited file a check runs, or one that holds decisions, it also shows the
diff against `main` (of a file over 64 KiB, one that isn't text, or a
submodule, the `git diff` command to see it).

Each approval holds for exactly what you saw: the content of that file,
the dropped line or glob, the reviewer's new `run`
line, the deleted test file, the line a possible secret is on. The rest of
the branch can still change; a change to what you approved asks again.
`reeve approve` refuses when the branch has moved since that `reeve done`,
so what it shows is what the branch holds, and when `main` has another
version of a changed file by then.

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

### Approving in the session

With `approvals: session` on `main`, the agent can ask you in its own
session, which helps where you have no terminal, as in a cloud session or
on your phone. When `reeve done` needs you, an agent's run doesn't wait:
it names one command, such as

```
reeve approve --in-session --id 3f9a2c1b07de --what 'approve on fix/tidy: deleting test file old_test.go' fix/tidy
```

and the agent runs it. reeve's hook has the agent's tool ask you whether
the command may run, and the command says what you approve. Allow it and,
once that call has run, the hook keeps the approval, as `reeve approve`
would; the agent's next `reeve done` pushes. Deny it and nothing is kept.

The hook asks only for exactly that command, run alone, with the agent's
own description of the call, if the tool shows one, empty or the same
words as `--what`; anything else it denies, naming the command to run. So
what you read in the prompt is what you approve. `--id` holds for exactly
what waits: after another commit, or another item, `reeve done` names a
new one. The command itself keeps nothing: the hook notes which call in
which session it asked you about, and keeps the approval only after that
call has run, so a command run any other way approves nothing, and one
prompt approves once.

It covers deleted test files, dropped or changed `commands:` lines, test
globs, `decisions:` entries and reviewers, code that goes against a
decision, and possible secrets. A test file can also be
approved before it is deleted, when the deletion can't wait for a
`reeve done` (the old test breaks the commit, say): the hook blocks the
agent's delete, adds it to what waits, and names the same kind of command;
once you allowed it, the delete goes through. A change to a file a check
runs (a Makefile, a script) or to a decisions file is too long for a prompt, and a change to
`approvals:` is about the approvals themselves: those still need
`reeve approve <branch>` in your terminal, and `reeve done` says so.

What you approve is listed in the command's `--what`, which the prompt
shows in full; the hook's own line above it may be cut short. A command
too long for a prompt to show (a few dozen test files) isn't offered: you
approve those in your terminal.

The hook asks only where the tool can promise that you see the question.
In Claude Code that is the `default`, `acceptEdits` and `auto` permission
modes; in `bypassPermissions`, `dontAsk` and `plan`, or in a `claude -p`
run, it denies and names `reeve approve` in your terminal. A tool other
than Claude Code asks you only once its driver makes that promise and its
plugin reports a call after it runs
([providers/README.md](../providers/README.md#the-driver)).

### Approving from another device

When nobody sits at the agent's machine, as with a headless `claude -p`
in a container, an approver service elsewhere can approve for you. It
holds an ed25519 private key the agent never sees, and `main` lists the
public key:

```yaml
approvers:
  - name: homeserver
    key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA… # or ed25519:<base64 of the 32-byte key>
```

Only `main`'s `approvers:` count; a branch's own never do for its own
run. A key that doesn't read fails `reeve check`, like any bad config.
Without `approvers:`, nothing here applies and reeve works as before.

`reeve approval key <file>` makes a key: it writes the private key file
(the 32-byte seed in base64, readable by you alone; it never overwrites
one) and prints the lines for `approvers:`.

The loop, run by whatever starts the agent (an orchestrator, outside its
process tree):

1. The agent's `reeve done` exits 3, or 1 for a possible secret. Either
   way it leaves what waits for `reeve pending`.
2. `reeve pending --json <branch>` prints it: the branch, the commit
   checked (`head`, and `current` while the branch is still there), an
   `id`, and each item: its `key`, `kind`, `summary`, whether it is
   `signable`, and for a changed file a check runs or one that holds decisions, the
   change. Anyone
   may run it; it changes nothing.
3. On yes, the service signs:
   `reeve approval sign --key <file> < pending.json` signs the signable
   items, adds `issued` and `expires` (`--expires`, 24 hours by default)
   and prints the envelope.
4. `reeve approve --signed <file> <branch>` (`-` for stdin) checks the
   signature against `main`'s keys, the branch and the expiry, and keeps
   the approval in `.git/reeve/`. It needs no terminal.
5. The next `reeve done` pushes. An agent's `reeve done` that is still
   waiting sees it too and pushes in the same run; past its wait, rerun it.

Show the human what the envelope's `statement` says, not your own reading
of `reeve pending --json`: the pending file is the agent's to write, and
the statement is what reeve holds the signature to. reeve reads both
strictly: a key twice, or spelled in another case, is refused.

The statement signed is JSON, exactly as received, after
`reeve-approval-v1` and a NUL byte:

```json
{"v":1,"branch":"fix/tidy","head":"3f9a2c1…",
 "items":[{"key":"…","kind":"test","summary":"deleting test file old_test.go"}],
 "issued":"2026-12-20T21:30:00Z","expires":"2026-12-21T21:30:00Z"}
```

Each item's `key` is a hash of exactly what is approved, as for
`reeve approve`, so a signed approval holds for that content however the
branch is rebased, and a change to it asks again. `head` is for you to
read. reeve checks the signature again each time it reads the approval:
with a key `main` lists then, so removing a key on `main` revokes what it
signed; for this branch; and only while the kind and summary signed are
the ones reeve gives the item now.

`expires` is checked once, when `reeve approve --signed` keeps the
approval. It doesn't limit an agent that can write `.git/reeve/`: an
envelope kept there holds while `main` lists its key, for the same
content on a branch of the same name.

`main` lists the keys, so a `main` the agent moved could list its own.
`reeve done` counts a signed approval only when its first step, sync
main, left `main` at the remote's `main` as it fetched it; otherwise it
leaves them out and says so in the report, and approvals made in the
terminal or the session still count. The hook's test-file guard counts
one with the keys it cached from `main`; `reeve done` checks again before
it pushes.

A signature covers deleted test files (the guard's block before a
deletion adds it to what waits, too), dropped or changed `commands:`
lines, dropped test globs and `decisions:` entries, dropped or changed
reviewers, code that goes against a decision, possible secrets, and changed files a check runs or
that hold decisions. It never covers a change to
`approvals:` or `approvers:`, which is about who approves: `reeve pending`
marks those, and they need `reeve approve <branch>` in your terminal.

#### A changed file

For a changed file one of `main`'s lines runs, or one that holds decisions, the item's `run` holds
what reeve compares of each copy, for the service to show as a diff:
`run.main` and `run.branch`, the whole file or a `package.json`'s
`scripts` value as its JSON text, `""` where that side has none.
`reeve approval sign` signs it only where those hash to the item's key,
in lowercase hex `sha256("ask" NUL shown NUL run.main NUL run.branch)`
over the UTF-8 bytes, NUL being a zero byte; a signer of your own must
check the same. Where either copy is over 64 KiB, isn't UTF-8 text, or
holds a NUL byte, or a path that holds decisions is a submodule or has a line break in
its name, the item has no `run`, isn't signable, and says why in
`unsignable`; approve it in your terminal. The session never approves a
changed file: it is too long for a prompt.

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
