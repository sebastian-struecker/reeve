# Hooks

reeve works through two kinds of hooks: the agent tool's plugin, which calls
reeve on every tool call, and git hooks in each clone, which guard commits
and pushes whatever runs them.

## Plugin hooks

```mermaid
sequenceDiagram
    participant A as Agent tool
    participant P as Plugin
    participant R as reeve hook
    A->>P: hook event (SessionStart, PreToolUse, PostToolUse)
    P->>R: reeve hook --provider id Event, payload on stdin
    R->>R: driver decodes the payload, rules read from main
    alt SessionStart
        R-->>A: reeve's rules
    else PreToolUse
        R-->>A: allow, or block and say what to do instead
    else PostToolUse
        R-->>A: format check on the edited file
    end
```

The plugin calls reeve only if it is on PATH. Outside a reeve repo, and
for reeve's own reviewers, the hook stays silent; a reeve bug never
blocks a tool call, except one that keeps the guards from checking it:
that call is denied, as one reeve can't read is.

- **Guards** block `git push` (work ends with `reeve done`), skipping git
  hooks, the human-only flags and commands, `reeve hook` itself (what it
  reads counts as what the tool did and what you answered), and any
  command the repo lists under `bare:`. They also block turning git's hooks off: git settings
  that skip hooks or redefine a command (`core.hooksPath`, `alias.*`,
  `reeve.*`, also through `-c`), changing which remote git asks for `main`
  or how it reaches it (`git remote add`, `set-url`, `rename`, `remove`;
  `remote.*`, `url.*`, `http.*`, `core.sshCommand`, `core.gitProxy`,
  `branch.main.remote`, `git branch --set-upstream-to` for `main`), and
  writes to `.git/hooks`, `.git/config`,
  `.git/reeve` and the refs by a redirect, `tee`, `cp`, `mv`, `rm` or
  `chmod`. The guards read the common ways; a sandbox
  ([SECURITY.md](../SECURITY.md#running-reeve-in-a-sandbox)) keeps the
  rest out of reach. A tool call reeve can't read is denied, and so is
  `env -S`, whose value env splits by its own rules. The guards read the
  shell, file and search tools; another tool, such as an MCP server's,
  passes unchecked.
- **Test files:** deleting a test file `main` has, or renaming it to a
  path that isn't a test ([stacks.md](stacks.md#test-files)), is blocked
  unless main's config sets `approvals: off`; the agent says why and
  stops. You can approve the deletion beforehand with
  `reeve approve --test-delete <path> <branch>`, and the agent may then
  delete it; otherwise `reeve done` waits for `reeve approve`. With
  `approvals: session` the block also names the command that asks you in
  the agent's session, when what it approves fits in a prompt
  ([config.md](config.md#approving-in-the-session)).
  The path may be a folder or a quoted glob (`'src/**/*.test.ts'`), and
  the flag repeats, so one approval covers a whole move of tests; a
  blocked command that takes several away names them all in one command.
  The guard reads `rm`, `unlink`, `rmdir`, `shred`, `git rm`, `mv`,
  `git mv` and `find` with `-delete` or `-exec rm`; paths the shell must
  work out (`$VAR`, `cd "$D" && rm …`) and programs it doesn't know
  (`xargs rm`, a script) aren't seen. `reeve done` still asks about every
  one.
- **After each edit:** `commands.format_check` on the edited file.
- **Session start:** reeve's rules, which say how to work with reeve and
  finish with `reeve done`.

A tool whose hooks can't stop a call before it runs gets the blocks as
reports after the call.

## Git hooks

`reeve init` installs these in the clone; `reeve init --git-hooks` adds them to
another clone of a repo already set up. `reeve start` updates the ones an
older reeve wrote; it leaves a newer reeve's alone, and one you edited since
this reeve wrote it (`reeve init --git-hooks` overwrites that).

- **pre-commit** runs `reeve check --quiet`: it prints only the
  failed steps and a count of the warnings (`reeve check` shows them).
- **pre-push** stops a push of a session branch, or any push an agent
  runs, that doesn't come from `reeve done`.
- **reference-transaction** stops an agent from moving `main` (a commit,
  reset, merge or `update-ref`), since reeve reads its rules from there,
  except to fast-forward it to the remote's `main`, which it asks the
  remote for on the spot. It needs git 2.28 or later, and git 2.46 or
  later to also stop `git symbolic-ref` from pointing `main` elsewhere,
  since older git runs no hook for that.

`reeve clean`, `reeve start` and `reeve done` (but not `reeve done
--draft`, which stays offline) make that fast-forward themselves, so once
you merge on the remote, whichever host it is, an agent's `reeve clean`
brings `main` up to date and removes the session, and a `reeve done`
rebases on and is reviewed against what was merged. They leave `main` alone when it has commits the remote
lacks, or when its checkout has uncommitted changes. You push and update
`main` and other branches as usual. A clone without
the hooks is drift until it runs `reeve init --git-hooks`, or
`--no-git-hooks` to go without. With `core.hooksPath` set, reeve writes no
hooks and prints what to call from yours. If `core.hooksPath` is set
later, over reeve's hooks, `reeve done` refuses until it is unset.

## Who counts as an agent

reeve treats a call as an agent's when a provider's agent variables are set
(`CLAUDECODE` for Claude Code), `REEVE_AGENT=1` is set, or it runs below one
of the tool's processes. An agent can't use the human-only flags or
`reeve remove` or `reeve approve`, but for `reeve approve --in-session`
with `approvals: session` ([config.md](config.md#approving-in-the-session)). When something needs your approval,
`reeve done` names the `reeve approve` command for you, waits a few minutes
for it, and exits 3 if it doesn't come.

A process outside the agent's process tree, without its variables, such
as an orchestrator that starts headless agents, isn't an agent. It may
run `reeve pending` and `reeve approve --signed`, which needs no terminal:
the signature of an approver `main` lists is what approves
([config.md](config.md#approving-from-another-device)).

What a sandbox around the agent adds to these guards, and which paths it
should keep read-only, is in
[SECURITY.md](../SECURITY.md#running-reeve-in-a-sandbox).
