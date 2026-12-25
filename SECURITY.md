# Security policy

reeve runs on every tool call of a coding agent and decides what the agent may
do, so a way around its guards is a security problem too.

## Reporting a vulnerability

Please don't open a public issue. Report it privately through GitHub:
**Security → Report a vulnerability** on this repository
([direct link](https://github.com/sebastian-struecker/reeve/security/advisories/new)).

Include what you found, how to reproduce it, the reeve version (`reeve version`),
your OS and, if it matters, your Claude Code version.

You'll get an answer within a week. Once a fix is released, the advisory is
published and you're credited unless you'd rather not be.

## What counts

- A way for an agent inside a reeve session to get past a guard: push
  without `reeve done`, skip git hooks, run a human-only flag or command,
  delete a test file `main` has, move `main` to anything but the remote's
  `main`, keep an in-session approval (`approvals: session`) the human
  wasn't asked about or that differs from what their prompt showed.
- A signed approval reeve keeps or counts that no key on `main` signed,
  or that differs from what was signed: another branch, another item, or
  another kind or other words for it; or `reeve approval sign` signing a
  changed file a check runs for copies other than those its key hashes.
- A secret that the secrets scan should catch and doesn't, or one that reeve
  writes into a log, report or reviewer brief.
- A problem in the install script, the release archives or their
  checksums.
- reeve running a command from a branch that only `main` should be able to set.

reeve is the quality gate for coding agents you already trust to run on your
machine; it is not a sandbox. Its guards read the commands an agent runs
through its tools; they don't see a script that runs detached, outside the
agent's process tree (one a scheduler, a service or another terminal
starts, or one the agent's own shell forks off twice so it leaves that
tree), nor a tool reeve doesn't read, such as an MCP server's. `reeve hook`
is blocked only as a command the guards read: any script that runs it, even
inside the process tree, can fake an in-session approval. Its git hooks
live in this clone, so a copy of the repo (`git clone`, `cp -r .git`) has
none, and the one that keeps an agent from moving `main` needs git 2.28 or
later. That hook lets an agent fast-forward `main` to the remote's `main`,
asked live (`reeve clean`, `reeve start` and `reeve done` do), so reeve trusts whatever
the remote's `main` holds: if an agent can merge there, by its token or
the hosting service's API, it can change the rules reeve reads. Protect `main` on
the remote if that matters to you. The hook asks the remote without the
settings an agent's command carries in, and the guards keep an agent from
changing which remote it asks, but a remote that is a folder on this
machine is only as safe as that folder. A sandbox keeps most of those in; "Running reeve in a sandbox" below
says what it can't. Harm an agent can do in ways reeve never claims to guard
against is not a vulnerability, though you're welcome to report it as an
issue.

### Signed approvals

With `approvers:` on `main` ([docs/config.md](docs/config.md#approving-from-another-device)),
the approver service's private key is what approves. Keep it out of the
agent's reach: not in its environment, a secret mounted into its
container, or its image. Give each service a key of its own, and to
revoke one, remove it from `main`. The pending file a service signs from
is the agent's to write, so what it shows may lie; a signature counts
only for the key `reeve done` computes, so a lie approves nothing.
reeve counts a signed approval only
while `main` is the remote's `main`, so it trusts the remote as
`.git/config` names it, like the rest of reeve. Approvals made in the
terminal or the session keep the trust they have today.

## Running reeve in a sandbox

A sandbox around the agent that can deny writes to paths keeps the files
reeve's guards depend on out of reach of everything the agent runs, including
what the hook doesn't see. A script a scheduler or service starts for the
agent runs outside the sandbox, and neither can stop it. reeve ships no
sandbox. Make these read-only for the agent:

- `.git/hooks/`, where the pre-commit, pre-push and
  reference-transaction hooks live.
- `.git/config` and your global git config (`~/.gitconfig`,
  `~/.config/git/`), which can set `core.hooksPath` and aliases. `reeve init`,
  `reeve start`, `reeve clean` and `reeve remove` write `.git/config`, so run them
  outside the sandbox. `reeve done` still pushes, but can't record the
  branch's upstream.
- The installed reeve (`~/.local/bin/reeve`, or wherever `REEVE_PREFIX` or
  Homebrew put it) and the agent's reeve plugin.

A session tested this way, with writes allowed only to the worktree, the
clone's `.git/` (but `hooks/` and `config`), the temporary folder and the
toolchain's caches, runs the whole journey: commits with the pre-commit
hook, `reeve done`, the push. For Claude Code's sandbox, in the repo's
`.claude/settings.json` (`reeve start` puts worktrees beside the clone, in
`<clone>-worktrees/`, outside the working folder of the session that
started them):

```json
{
  "sandbox": {
    "enabled": true,
    "filesystem": {
      "allowWrite": ["/path/to/clone/.git"],
      "denyWrite": ["/path/to/clone/.git/hooks", "/path/to/clone/.git/config", "~/.gitconfig", "~/.config/git", "~/.local/bin"]
    },
    "network": {
      "allowedDomains": ["github.com", "api.anthropic.com"]
    }
  }
}
```

The network list needs the remote's host for the push and what the
reviewers call; add your package registries for the tests. The plugin's
hooks run outside Claude Code's sandbox, so they keep reading
`.git/reeve/` and `main`.

`.git/refs/` has to stay writable for the agent's commits, so a script
the hook doesn't see, without the agent's environment, can still move
`main`.

`.git/reeve/` has to stay writable, because `reeve done` writes its review and
report there. Both also trust what is kept there: the hook the settings
it cached from `main`, `reeve done` the answers to findings and the pass
cache of steps that passed on a tree. A signed approval there is checked
again on each read, so writing one doesn't approve. A write there
that the hook misses can change them, and a sandbox doesn't close that gap.

A sandbox can't tell `reeve done`'s push from any other, so the pre-push hook
stays the push guard. A push the reeve hook doesn't see, such as a detached
script's, can skip it with `--no-verify` or `REEVE_DONE_PUSH=1`, or push
from a copy of the repo.

## Supported versions

Only the latest release gets fixes.
