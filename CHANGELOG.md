# Changelog

What changed in each release that users would notice. reeve is before 1.0:
commands, flags and `.reeve/config.yaml` may still change between minor
versions, and each such change is listed here.

## Unreleased

- The command guards now read more of what bash runs: commands
  substituted in an unquoted heredoc, in `${…}` or in `$((…))`, nested
  backquotes, a `case` inside `$(…)`, words quoted as `$"…"`, a shell's
  script after options such as `bash -o pipefail -c`, and
  `git --attr-source <tree> push`.
- The guard for test files no longer loses its place after a `cd` in a
  subshell: `(cd sub && make); rm a_test.go` is checked in the folder
  the `rm` runs in.
- The command guards now block `reeve hook` when an agent runs it directly.
  With `approvals: session` it could report a prompt you never saw as
  allowed, and so keep an approval you never gave. A script that runs it
  still isn't seen.
- Keep your decisions with the repo: with `decisions: [DECISIONS.md]` on
  `main`, agents are told to read the file, to ask you before a decision
  that is hard to undo, and to write down what you decided. A branch that
  edits the file waits for your approval of the exact text. Code that goes
  against an entry is an `against-decision` finding, which the agent fixes
  or you allow ([docs](docs/config.md#decisions)). An older reeve calls
  `decisions:` an unknown key, so update it on every machine first.
  Without the key, nothing changes.
- `reeve approve` shows the diff of a changed file it asks about, such as a
  Makefile, not only its name.
- The rules an agent gets at session start no longer say things twice,
  and say what `approvals: off` changes and when a line added to
  `commands:` waits for the merge.
- With `approvals: session`, the rules and `/reeve:done` no longer tell
  the agent to stop, or never to run `reeve approve`, when `reeve done`
  names the `reeve approve --in-session` command that asks you.

## 0.28.0

- Approve from another device: with `approvers:` (ed25519 public keys)
  on `main`, an approver service outside the agent's reach signs what
  `reeve pending --json` shows with `reeve approval sign`, and
  `reeve approve --signed` keeps it without a terminal; a `reeve done`
  still waiting pushes. `reeve approval key` makes the key. Without
  `approvers:`, nothing changes.
- A signature covers deleted test files, dropped or changed command lines,
  test globs and reviewers, possible secrets, and changed files a check
  runs up to 64 KiB a copy; a change to `approvals:` or `approvers:` still
  needs the terminal.
- A changed reviewer is now shown with its new `run` line and lens. Those
  words are part of what an approval holds for, so a reviewer change you
  approved before upgrading asks once more.

## 0.27.0

- `reeve start --here --type <type>` makes the branch of a worktree that
  another tool made (an agent tool's own worktrees, an app that runs
  several agents) a session, so `reeve done` finishes it.
- Several sessions in one clone no longer trip over git's locks: `reeve
  start` could fail with "could not lock config file" while another
  session started, and a sync of `main` that lost the race to another
  session warned that `main` stayed as it was although it had just moved.
  reeve now waits out another session's move of `main`, and has git write
  its messages in English whatever the locale, so it recognises a held
  lock there too.
- A second `reeve done` on a branch while one still runs there stops at
  once and names the running one's pid, rather than rebasing the same
  worktree and writing the same review and report.
- docs/hooks.md says that stopping an agent's `git symbolic-ref` on
  `main` needs git 2.46 or later: older git runs no
  reference-transaction hook for it.

## 0.26.0

- With `approvals: session`, deleting a test file `main` has can be
  approved in the agent's session before any `reeve done`: the hook's
  block names the `reeve approve --in-session …` command, and once you
  allowed it the delete goes through. Before, only `reeve approve
  --test-delete` in your terminal could.
- An in-session approval too long for Claude Code's prompt to show in full
  (a few dozen test files) isn't offered; `reeve done` and the hook name
  `reeve approve` in your terminal instead. Claude Code withholds a
  command past about 4,000 bytes but still offers Yes.

## 0.25.0

- When `reeve done` needs your approval and the repo doesn't use
  `approvals: session`, an agent's run says that setting would let the
  agent ask you in its session, so the agent can tell you it exists.

## 0.24.0

- `approvals: session` lets the agent ask you for an approval in its own
  session instead of your terminal. When `reeve done` needs you, the
  agent's run names one command, `reeve approve --in-session …`, which
  says what you approve; the agent runs it, and Claude Code asks you
  whether it may. Allow it and, once it has run, reeve's hook keeps the
  approval; the next `reeve done` pushes. It covers deleted test files, dropped or changed `commands:`
  lines, test globs and reviewers, and possible secrets; a change to a
  file a check runs, or to `approvals:` itself, still needs `reeve approve`
  in your terminal. In Claude Code's `bypassPermissions`, `dontAsk` and
  `plan` modes nobody would be asked, so reeve refuses it there. A branch
  that sets `approvals: session` where main asks is itself asked about.
- What you approve, in `reeve approve`, the report and the in-session
  prompt, shows Unicode bidi overrides and zero-width characters escaped,
  so a file name or a config value can't reorder or hide part of it.
- `reeve commands` lets an agent draft the repo's `commands:`: it reads a
  draft on stdin, wants a test and a lint line where it recognises a
  stack, runs each line once in a temporary worktree and, with `--write`,
  writes them to `.reeve/config.yaml` for you to commit. A slot the draft
  leaves out keeps its lines. The Claude Code plugin's new `commands`
  skill (`/reeve:commands`) drives it.
- `reeve init` no longer suggests commands or asks about them: it names
  the stacks it recognised, writes their test file globs and an empty
  `commands:`, and points to `reeve commands`. The stacks no longer carry
  commands, so `stack.yaml`'s `test`, `lint`, `audit`, `analyze`, `setup`,
  `workspace`, `vars`, `reads` and `standalone` keys are gone.

## 0.23.0

- On a terminal without `--provider`, `reeve init` asks `[Y/n]` for each
  provider's plugin instead of showing a multi-select list.
- `reeve init --upgrade` is gone. When reeve's `.gitignore` block is
  missing or out of date, `reeve check` and `reeve done`'s report now name
  the files to ignore (`add .claude/settings.local.json to .gitignore`);
  any line of the repo's own that ignores them fixes it.
- The guards block every `env -S` (`--split-string`), whatever its value,
  instead of reading the value by env's rules: run the command without
  it.

## 0.22.0

- Built with Go 1.27.5, which fixes GO-2026-7038 (excessive memory use
  when decoding JSON).
- One `reeve approve --test-delete` covers many test files: it takes a
  folder or a quoted glob as well as a file (`--test-delete src/entry`,
  `--test-delete 'src/**/*.test.ts'`) and asks once for every test file
  main has there. When the guard blocks a command that takes several test
  files away, it names them all and one command for them, by the folder or
  glob the agent used, instead of the first file alone (the first ten,
  and a count of the rest), and tells the agent to ask for all the tests
  it means to move at once. A path with brackets, such as Next.js's
  `app/[id]`, is taken as the path it names as well as a glob.
- The test guard no longer lets through a path whose glob characters are
  quoted or escaped, whole or in part, such as
  `rm 'app/[id]/page.test.tsx'` or `rm -rf 'app/[id]'/*`; it read the
  brackets as a pattern that didn't match the file.
- A Bash call with an unclosed quote inside `$(…)` or `<(…)`, such as
  `` echo $(` `` or `echo $('`, or one ending in a wrapper's option that
  takes a value, such as `env -u`, no longer crashes the hook, which let
  the whole call through unchecked, earlier commands included.
- An internal error that keeps the guards from checking a tool call now
  denies the call and is logged in `.git/reeve/hook-errors.log`, as a call
  reeve can't read is denied; before, the call went through unchecked.
  Other hook events still never block.
- The guards read a wrapper's options as the wrapper does: one that takes
  a value at the end of a bundle (`sudo -iu root git push`), the long and
  abbreviated forms (`sudo --user root`, `env --uns X`), `time -o`, and
  `env -S 'git push'`, whose value is the command, split by env's own
  rules, with its `GIT_CONFIG_*` assignments. They took the value
  for the command, or skipped the command, and let the real one through.
  An `env -S` value with a `$`, or one env refuses, is now blocked: what
  it runs depends on the variables, so reeve can't check it.
- The guards decode `$'…'` as bash does (`git $'\x70ush'` is `git push`)
  and read the body of `function f { …; }`; both hid a command from them.

## 0.21.0

- A finding the reviewer raises again keeps its id: the brief lists the
  earlier findings with their ids, and a reviewer that finds an answer
  doesn't hold names the finding (`"again": "<id>"`) instead of filing a new
  one. The finding takes the new text, needs a new answer, and `reeve done`
  and the report show the answer it was raised against.
- A finding's kind comes from a fixed list of 22 (`docs/config.md` names
  them), instead of whatever slug the reviewer picked: a few common
  variants map to their kind, anything else is `other`. A chore's weakened
  test is now `weak-test`, not `weakened-test`.

## 0.20.0

- `commands.setup` prepares a new worktree, such as installing its
  dependencies: `reeve start` runs it in each new worktree, so a session no
  longer starts without `node_modules`, and `reeve setup` runs it again.
  `reeve init` offers the stack's install command from the lockfile (npm,
  pnpm, Yarn, Bun, uv, Poetry, Composer). An older reeve refuses a config
  with `commands.setup`: upgrade everyone who works on the repo first.
- `reeve test`, `reeve lint` and `reeve audit` go on past a line that
  can't start (its `dir:` is missing), as past one that fails.
- The reviewers flag comment noise (`comment-noise`, low severity):
  comments that restate the code, narrate the change or speak to the
  reviewer.

## 0.19.2

- In Claude Code, an agent now leaves its session's worktree with the
  ExitWorktree tool before it starts another session or runs `reeve clean`:
  `reeve start`, the rules and `reeve clean` tell it to. A session left tied
  to a worktree that `reeve clean` then removed could run no command at all.

## 0.19.1

- `reeve status` and `reeve clean` count a session as merged when main
  holds a commit with exactly its files, even though main merged it as
  other commits and has changed those files since.

## 0.19.0

- `reeve clean` removes a merged session's worktree when its only ignored
  files are build output the stack's tools can make again
  (`node_modules`, `dist`, `target`, `.venv`, …): they go with the
  worktree instead of keeping it. Other ignored files, such as `.env`,
  still keep it.
- `reeve clean` no longer reads every file in an ignored folder such as
  `node_modules/`: a kept worktree's message names the folder once, and
  lists at most five paths, then how many more.

## 0.18.0

- `reeve status` and `reeve clean` say why they keep a session whose
  remote branch is gone but that isn't merged, such as "merging it into
  main conflicts in x.ts" when the pull request merged a newer version
  than this clone's branch, and how to delete it yourself. `reeve remove`
  says the same for each session it waits for, with the commands to
  delete it, and no longer claims that reeve can't see squash or rebase
  merges.
- `reeve approve` on a detached HEAD asks you to name the session branch.
  `reeve done`, `reeve answer`, `reeve approve` and `reeve report` say
  "HEAD is detached" only when it is, and show any other git error as it
  is.
- The hook reads short options grouped together, such as `mv -ft /tmp
  x_test.go`: an agent can no longer move a test file away, or overwrite a
  protected file, past it this way.

## 0.17.0

- `reeve clean` counts a merged session whose worktree folder is already
  gone as removed, also when git had the worktree locked: it drops git's
  record and deletes the branch instead of failing.
- **Breaking:** `reeve done` no longer asks for approval on the terminal.
  When something needs you (a change to what main's checks run or a
  deleted test file), it names `reeve approve <branch>`. You run that in
  your terminal, from the main checkout or any worktree; it runs no
  check, shows what waits and asks y/N. An agent's `reeve done` waits for
  it until 3 minutes before the agent's command timeout (7 minutes in
  Claude Code) and then pushes; otherwise it exits 3 and the next
  `reeve done` pushes. An approval holds for exactly what you saw, so the
  agent can keep fixing other things, and a change to what you approved
  asks again. A failed run names what the push will also need, so you
  can approve early.
- A possible secret that is a false positive is approved the same way,
  with `reeve approve <branch>`; the next `reeve done` passes it, and it
  no longer asks on every run.
- `reeve approve --test-delete <path> [branch]` approves deleting a test
  file main has before the agent does it: the guard that blocked the
  agent names the command, then lets the deletion through, and
  `reeve done` doesn't ask about it again.
- `level` in `.reeve/config.yaml` no longer does anything, and
  `reeve init --level` is gone. A config that sets it still loads; the
  drift check says to delete the line. Each part of `strict` now has its
  own home:
  - The breaker is an ordinary reviewer: add one with `lens: breaker` to
    `reviewers:` ([docs/config.md](docs/config.md#reviewers) shows the
    entry). Providers no longer ship a default breaker, so a `strict` repo
    reviews without one until it lists it.
  - A failing dependency audit blocks the push only when the branch
    changed a dependency file, as it did at `standard`.
  - Declining a `high` finding no longer waits for your approval on the
    terminal. Like every declined finding, it goes into the pull request
    snippet, where the reviewer sees it with the diff.
- `reeve done` asks you before a branch drops or changes one of main's
  reviewers, as it does for main's `commands:` lines.

## 0.16.1

- `reeve test`, `reeve lint` and `reeve audit` treat a folder the branch
  deleted as `reeve done` does: main's line in that folder is
  skipped instead of stopping the run with an error, and it no longer keeps
  the lines the branch adds from running.

## 0.16.0

- Every install of reeve (Homebrew, the install script, `make install`)
  carries its Claude Code plugin in `share/reeve`, and `reeve init` has
  Claude Code read the plugin from there. Upgrading reeve now upgrades the
  plugin too, in every repo, from the next session on; before, each repo
  kept the plugin version it was set up with. A reeve installed without
  the folder (`go install`) adds the plugin from GitHub only when Claude
  Code has none.
- `reeve init --plugins` enables the plugins of the providers in
  `.reeve/config.yaml` for a clone of a repo already set up, and moves the
  Claude Code plugin to the one beside this reeve. Run it once in one repo
  after upgrading: the move applies to every repo. The drift check
  suggests it for a clone without the plugin, instead of the commands to
  type.

## 0.15.0

- `reeve done` first brings `main` up to the remote's `main`, as `reeve
  start` and `reeve clean` do, so a branch is rebased on and reviewed
  against what was merged there, not a `main` that fell behind. Its
  `sync main` step warns when `main` stays behind; `--draft` skips it.
- The review reports a dependency a change adds only when the change
  doesn't need it or the repo already has something that does the same
  job, so a needed one no longer asks for an answer.
- `commands.format_check` may run for 5 seconds, not 1. When it runs past
  that you are told, instead of only in reeve's error log, and the session
  skips it from then on.
- An agent in Claude Code that runs `reeve start` is told to load the
  EnterWorktree tool first when it is deferred, so it moves into the
  worktree instead of prefixing every command with `cd`.
- A reviewer whose answer reeve can't read is run once more, within what
  is left of its time, before its answer becomes a finding to answer.

## 0.14.0

- `reeve clean` and `reeve start` first bring `main` up to the remote's
  `main` (a fast-forward, never over uncommitted changes), so a merge on
  the remote (GitHub, GitLab or any other) is all it takes: tell the
  agent the work is merged and its `reeve clean` removes the session. reeve's git hook lets an agent move
  `main` only this way, and an agent may no longer change remotes or the
  settings that say how git reaches them. Run `reeve init --git-hooks`, or
  `reeve start`, to get the new hook.
- A session that was squash- or rebase-merged counts as merged: `reeve
  status` says so and `reeve clean` removes it (with git 2.38 or later).
- `reeve clean` keeps the worktree it runs in, and says to run it from the
  clone.
- The rules reeve gives agents say that a review finding asking to change
  what the work covers, such as a new command, test suite or check, is
  yours to decide: the agent asks you before answering it.
- A `commands:` line a branch adds runs on that branch, after main's, in
  `reeve done`, `reeve check`, `reeve test`, `reeve lint` and `reeve
  audit`: a repo's first branch no longer skips the lint and test steps it
  sets up. A slot where the branch drops or changes one of main's lines
  still waits for the merge and asks you.
- An agent that runs `reeve start` is told to move its session into the
  new worktree and work only there (in Claude Code, with its EnterWorktree
  tool), instead of how to launch another agent there. reeve's rules tell
  the agent to start new work this way, never in the main checkout.

## 0.13.0

- `reeve status` shows how each session's last `reeve done` ended:
  pushed, findings to answer, failed, or waiting for your approval, and
  whether the branch has commits since.
- A step that waits for your approval shows `wait`, not `ok`, and the
  report's Result says nothing was pushed while it waits.
- When `reeve done` fails, it also names what the push will need you to
  approve, so you hear of it on the first run.
- `reeve done` says "the checks passed" before the push, not "every step
  passed".
- `reeve done` asks the push remote right after the rebase, so you hear
  in a second, not after the checks and the review, that it can't reach
  it. The checks still run.
- When `reeve done` can't reach the push remote, it prints git's reason in
  one line, not git's whole message. When the remote's URL is a relative
  path, which git reads from the session's worktree and not the clone, it
  says so and gives the `git remote set-url` with the absolute path.
- `reeve init` ends with a short "Before your first reeve done" list
  when the config still lacks the test and lint commands or a reviewer,
  in place of lines spread through its output.
