# Agents without a plugin

reeve has a plugin for Claude Code. Any other agent tool can work with
reeve too, with less help while the agent works.

## What a plugin gives

- **Guards and edit checks** while the agent works: the plugin's
  hooks call `reeve hook` on every tool call ([hooks.md](hooks.md)).
- **Reviewers:** a repo that sets no `reviewers:` gets every listed
  provider's default reviewers.
- **Sessions:** `reeve start` prints each provider's launch command (to
  an agent, its own tool's `enter_worktree`, after its `leave_worktree`) and copies its local files
  into the new worktree; `reeve clean` and reeve's `.gitignore` block
  know those files. A tool that makes its own worktrees runs `reeve
  start --here --type <type>` in one to make its branch a session; the
  local files it lacks are copied in.
- **Drift:** `reeve check` and done's report warn when a listed
  provider's plugin isn't enabled in this clone.

Without one, `reeve done`, `reeve check` and the other commands work the
same, and the git hooks still guard commits and pushes, but nothing stops
or guides the agent between them.

## Setting up

1. `reeve init --provider none`. The git hooks still guard commits and
   pushes; each other clone runs `reeve init --git-hooks` once.
2. Add one line to the instructions file your tool reads (`AGENTS.md`
   for most): ``This repo uses reeve. Run `reeve rules` and follow what it prints.``
3. Set `reviewers:` in `.reeve/config.yaml`
   ([config.md](config.md#reviewers)): without a provider there is no
   default reviewer, and `reeve done` stops until you set one. On a
   terminal, `reeve init` offers `reviewers: []` to go without review
   for now.
4. If your tool can set environment variables for the agent's commands,
   set `REEVE_AGENT=1`, so reeve refuses the agent the human-only flags.
