---
name: commands
description: Draft this repo's reeve commands (the setup, test, lint and audit lines in .reeve/config.yaml) from its CI, build files and scripts, have reeve run each line, and write them for the human to commit. Use when the human asks to set up reeve's commands, or when reeve says commands: test or lint are missing.
allowed-tools: Bash(reeve commands:*), Read, Grep, Glob
---
You draft the commands reeve's quality gate runs. reeve runs every line before it writes them; the human reviews and commits them. Never edit `.reeve/config.yaml` yourself and never commit: `reeve commands --write` writes it.

1. Read how the repo checks itself today, in this order: the CI workflows (`.github/workflows/`, `.gitlab-ci.yml` and the like), the Makefile or justfile, the manifests' scripts (`package.json`, `pyproject.toml`, ...), CONTRIBUTING and the README. Prefer what CI runs over what you would guess. Note where each line came from.
2. Write a `commands:` block with the slots you draft. Each slot you give replaces that slot in `.reeve/config.yaml`; one you leave out keeps its lines, and reeve runs those too. To remove a slot, tell the human. The slots:
   - `setup` runs first in each new worktree: install from the lockfile without rewriting it (`npm ci`, `uv sync --frozen`). It checks nothing.
   - `lint` runs first in reeve done and blocks the push when it fails. It only checks: no `--fix` or `--write`.
   - `test` runs beside the reviewers and blocks the push when it fails. Give each project folder a test line that runs there.
   - `audit` checks dependencies against advisories; it blocks only a branch that changes a dependency file.

   A line runs from the repo root, or in a folder as `{dir: web, run: npm test}`. Don't let a line swallow its failure (`|| true`, `; exit 0`): the human will see it in the diff.

   ```yaml
   commands:
     setup:
       - {dir: web, run: npm ci}
     lint: make lint
     test:
       - go test ./...
       - {dir: web, run: npm test}
     audit: govulncheck ./...
   ```
3. Run it with `reeve commands --write`, giving the draft on the command itself as a heredoc (not through `cat` or `echo`), with the Bash tool and `run_in_background: true` if the suite is slow (each line may run up to `--timeout`, 10m by default):

   ```sh
   reeve commands --write <<'EOF'
   commands:
     ...
   EOF
   ```

   It answers in JSON. `problems` lists what kept the lines from running or being written, such as a missing test or lint line where reeve recognised a project, or the config's commands changing during the run (run it again). Otherwise reeve ran every line once in a temporary worktree of the last commit, and each is `ok` or `failed`, with `why` and the end of its `output`. When every line passed (`"ok": true`), it wrote the config (`"written"`). If it prints an error instead of JSON, the YAML is wrong: fix it. Fix or drop failing lines and run it again. A line that fails because a tool isn't installed here is the human's call: drop it and say so.
4. Once it is written, stop and tell the human: the lines and where each came from, any line you dropped and why, and that they review `.reeve/config.yaml` and commit it on main themselves.
