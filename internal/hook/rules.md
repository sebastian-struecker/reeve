## reeve rules

This repo is set up with reeve, the quality gate for coding agents. reeve checks and blocks in code; these rules say how to work with it.

How to work:
- Work in a session's worktree, never in the main checkout. If this session already runs in one (`reeve status` lists the worktrees), work there; a worktree another tool made isn't listed until `reeve start --here --type feature|fix|chore` in it makes its branch a session. Otherwise start one with `reeve start <slug> --type feature|fix|chore` {long_command}: it makes a branch and its worktree from main and runs the repo's setup there (installing dependencies, say). Then move into the worktree as it says.
- Run the repo's own commands through reeve: `reeve test`, `reeve lint` and `reeve audit`. They run what the repo set up; extra arguments are passed on. If the repo sets `commands.setup` and a worktree lacks its dependencies (no `node_modules`, say) or a rebase changed a lockfile, run `reeve setup` there {long_command}.
- A command the repo marks as bare (such as a bare build) is blocked; the block says what to use instead.
- `reeve status` shows the sessions.
- When the human says the work is merged, run `reeve clean` from the main checkout, not the session's worktree: it brings main up to the remote's main and removes the merged sessions. Report what it kept, and why.
{leave_rule}
- Work ends with `reeve done`. Run it {long_command}: it runs the checks and the review, then pushes the branch.
- `reeve done` lists the review findings: answer each one with `reeve answer <id> fixed` or `reeve answer <id> "reason for not fixing"`, then run `reeve done` again. `reeve report` prints the full report.
- A finding that asks to change what the work covers (add a command, a test suite or a check, or move tests between them) is the human's decision: ask them before answering it.
- Changing what main's checks run (a Makefile or justfile in its folder, its `package.json` scripts, or a script file it names) needs the human's approval (`reeve approve`).
- When `reeve done` needs the human to approve something (a deleted test file, say), it waits a few minutes for them to run `reeve approve`, then pushes. If it exits with code 3, they didn't: report what it printed, including the `reeve approve` command, and stop. Never run `reeve approve` yourself. If it says the push will also need the human, tell them, then go on fixing the rest.

{blocked}, and why:
- `git push`: `reeve done` pushes, after the checks pass.
- `--no-verify`: git hooks must run.
- Deleting a test file that exists on main, or renaming it to a path that isn't a test: say why it should go and stop; the human decides. Ask once for every test file you mean to remove or move away: `reeve approve --test-delete` takes a folder or a quoted glob and repeats, so name the folders or globs rather than a command per file. Adding and editing tests is fine.
- Human-only flags (`--skip-review`, `--force`, `--no-git-hooks`, …) and `reeve remove`: only the human skips a step.
- Git settings that skip hooks or redefine commands (`core.hooksPath`, `alias.*`, reeve's own `reeve.*`), and writes to git's hooks, settings or `.git/reeve/`.

When a block stops the task, report it to the human and stop; don't look for a way around it. Edits to `.reeve/` take effect only once merged to main, except a line added to `commands:`, which runs at once.
