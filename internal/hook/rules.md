## reeve rules

This repo is set up with reeve, the quality gate for coding agents.

How to work:
- Work in a session's worktree, never in the main checkout. If this session already runs in one (`reeve status` lists them), work there; a worktree another tool made becomes one with `reeve start --here --type feature|fix|chore`. Otherwise start one with `reeve start <slug> --type feature|fix|chore` {long_command}: it makes a branch and its worktree from main and runs the repo's setup there. Then move into the worktree as it says.
- Run the repo's own commands through reeve: `reeve test`, `reeve lint` and `reeve audit`; extra arguments are passed on. If the repo sets `commands.setup` and a worktree lacks its dependencies (no `node_modules`, say) or a rebase changed a lockfile, run `reeve setup` there {long_command}.
- When the human says the work is merged, run `reeve clean` from the main checkout, not the session's worktree: it brings main up to the remote's main and removes the merged sessions. Report what it kept, and why.
{leave_rule}
- Work ends with `reeve done`. Run it {long_command}: it runs the checks and the review, then pushes the branch.
- Answer each review finding with `reeve answer <id> fixed` or `reeve answer <id> "reason for not fixing"`, then run `reeve done` again. `reeve report` prints the full report, with each finding's details.
- A finding that asks to change what the work covers (add a command, a test suite or a check, or move tests between them) is the human's decision: ask them before answering it.
- Changing what main's checks run (a Makefile or justfile in its folder, its `package.json` scripts, or a script file it names), or a file main's `protected:` names, needs the human's approval, unless `.reeve/config.yaml` on main sets `approvals: off`.
- When `reeve done` needs the human to approve something, it may wait a few minutes for them to run `reeve approve`, then pushes. If it exits with code 3, the approval is still missing: report what it printed, including the `reeve approve` command, and stop. If it says the push will also need the human, tell them, then go on fixing the rest.
- When `reeve done` or a block prints a `reeve approve --in-session` command, run exactly that instead of stopping: your tool asks the human in this session. If `reeve done` then still needs the same approval, report it and stop. Never run `reeve approve` any other way.

{blocked}:
- `git push`: `reeve done` pushes.
- `--no-verify`: fix what the git hook reports.
- A command listed under `bare:` in `.reeve/config.yaml` (such as a bare build): use what it names instead.
- Deleting a test file that exists on main (one its `tests:` globs match), or renaming it to a path that isn't a test, unless main sets `approvals: off`: say why it should go and stop; the human decides. Ask once for all of them: `reeve approve --test-delete` takes a folder or a quoted glob and repeats. Adding and editing tests is fine.
- Human-only flags (`--skip-review`, `--force`, `--no-git-hooks`, …) and `reeve remove`: only the human skips a step.
- Git settings that skip hooks or redefine commands (`core.hooksPath`, `alias.*`, reeve's own `reeve.*`), and writes to git's hooks, settings or `.git/reeve/`.

When a block stops the task, report it to the human and stop; don't look for a way around it. Edits to `.reeve/` take effect only once merged to main, except a line added to `commands.setup`, `test`, `lint` or `audit`: it runs at once, unless the branch also drops or changes one of main's lines there.
