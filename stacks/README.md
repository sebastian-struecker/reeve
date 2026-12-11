# Stacks

This folder holds the stacks reeve recognises, one per folder, as
`<id>/stack.yaml`. It is for contributors adding or changing a stack; how a
repo uses them is in [docs/stacks.md](../docs/stacks.md).

A stack definition does three things:

- gives `reeve init` its suggestions for the `commands:` slots (`test`,
  `lint`, `audit`), with the stack's analyzers added to `lint`;
- names its dependency files (manifests and lockfiles), which decide
  whether an audit blocks and when the reviewers are asked about new
  dependencies;
- names its test files, which a branch may not delete without the human;
- names the folders its tools rebuild, which don't keep a merged
  worktree from `reeve clean`;
- gives the command that prepares a new worktree (`setup`), such as
  installing its dependencies.

reeve embeds the stacks when it is built, so adding one means adding a
folder and rebuilding; no Go change. The id is the folder's name,
lowercase; the stack's fixture repo for the tests is
`internal/stacks/testdata/<id>/`.

## Locations

A stack is recognised at a **location**: the repo root, or a top-level
folder whose name doesn't start with `.`, that isn't `node_modules`,
`vendor`, `testdata` or `buildSrc`, and that git doesn't ignore. Its
`detect` file must be there. At the root its key is the id (`go`); in a
folder it is `<id>@<folder>` (`node@web`). Every file a stack definition
names (vars, conditions) is looked for in the location
first, then at the root, so a member finds the root's lockfile or
`gradlew`; a `./` path found at the root is rewritten relative to the
location (`../gradlew`).

Each stack at a location gets its own suggestions, even beside another
stack in the same folder. Before a stack's own command, `reeve init`
offers the folder's Makefile or justfile targets and `scripts/<slot>`,
except for a standalone stack (`standalone: true`, Docker), which checks
the languages, not itself. `reeve init` offers a line once, so Make's
`make test` beside Go's comes only from Go.

The conditions look only at the repo's files, never at what is installed,
so the suggestions read the same on every machine. `analyze` is different
from the other slots: every option that holds counts, and the analyzers
join the stack's own `lint`, each command once.

## stack.yaml

```yaml
name: Python                   # shown in docs/stacks.md's table
order: 40                      # unique; lower is tried first
files: [pyproject.toml, uv.lock, poetry.lock]
tests: ["**/test_*.py"]        # its test files
detect: pyproject.toml         # or a list: the first that exists

vars:                          # {runner} in a command
  runner:
    - {file: uv.lock, value: "uv run --frozen "}
    - {file: poetry.lock, value: "poetry run "}
    - {value: ""}

test:
  - {matches: '\[tool\.pytest\b', cmd: "{runner}pytest"}
  - {dir: tests, cmd: "{runner}pytest"}
lint:
  - {matches: '\[tool\.ruff\b', cmd: "{runner}ruff check ."}
analyze:
  - {matches: '\[tool\.mypy\b', cmd: "{runner}mypy ."}
```

A slot and a var are each a list of **options**. An option is a
flat map: what it gives (`cmd` or `value`) and conditions
beside it, all of which must hold. An option with no conditions always
holds, so it makes a good last fallback. A slot may also be a plain
string, short for one option with only `cmd`: `test: swift test`.
A condition used more than once can be named with a YAML anchor and
reused: `matches: &ruff '…'`, then `matches: *ruff`.

### Stack keys

| Key | Meaning |
|-----|---------|
| `name` | The stack's name, as the table in docs/stacks.md lists it. |
| `order` | A positive number, unique among the stacks. Lower is tried first. The shipped stacks use steps of 10, so a new one fits between two. |
| `files` | Its dependency files, by base name. |
| `rebuilt` | Folders its tools fill and can fill again (`node_modules`, `target`), by name, at any depth. When git ignores one as a whole (none of its files tracked), `reeve clean` deletes it with a merged session's worktree instead of keeping the worktree for it; an ignored file in a folder that also holds tracked files still keeps it. The names count in every repo, whatever its stacks, so list only folders that hold build output. |
| `tests` | Its test files, as doublestar globs from the repo root (`**/*_test.go`). `reeve init` writes them to the repo's `tests:`. A pattern that matches files of many kinds (`**`, `*/**`, `**/*.*`) is refused. |
| `detect` | The file, or a list of files, that makes a repo this stack; the first that exists is the one recognised. It is what `reeve init` shows as `(from …)`, and what `contains`, `matches` and `reads` look at. Without `detect` the stack only brings its `files`; `tests` needs `detect`. |
| `reads` | A built-in reader for the recognised file. `package-json`: its `scripts`, for `script:`; when it isn't valid JSON the stack isn't recognised. `makefile`: its targets, for `target:` (define … endef bodies, export lines and target-specific variables aren't targets). `gradle-project`: `contains` and `matches` see the recognised file, the root build file and, at the root, the build files of the projects settings includes. |
| `vars` | Values commands use as `{name}`. Each var is a list of options with `value`; the first that holds gives it, none gives "". |
| `test` | The test command: the first option that holds. |
| `lint` | The lint command: the first option that holds. |
| `audit` | The dependency audit: the first option that holds. It checks the dependencies against advisory data outside the repo, so `reeve done` blocks on it only when the branch changed one of the stack's `files`. |
| `analyze` | Analyzers: **every** option that holds, joined with ` && `, each command once. They join `lint`. List an analyzer behind a condition that shows the repo uses it (a config file, a dependency). |
| `setup` | What prepares a new worktree, such as installing the dependencies from the lockfile without rewriting it: the first option that holds. File conditions look at the location, then the root; a member that holds by the root's file alone installs at the root when the root is a `workspace` (offered once, on its own), and otherwise takes the first option that holds in its own folder, if any. Not the project's own setup targets: they may do more than install. |
| `workspace` | Conditions only, no `cmd`: any option that holds at the repo root makes it a workspace whose members install there (`pnpm-workspace.yaml`, `"workspaces"` in package.json). |
| `standalone` | `true`: a stack that checks something other than the code (Docker). `reeve init` offers only its own commands, not the folder's Makefile or justfile targets. |

### Option keys

What an option gives. Each option has exactly one, the one its list takes (`cmd` in a slot, `value` in a var):

| Key | Meaning |
|-----|---------|
| `cmd` | A slot's command. May use `{var}`. |
| `value` | A var's value; may be `""`. |

Conditions. A key that takes a list also takes a single string:

| Key | Holds when |
|-----|-----------|
| `file` | Every file listed exists (paths relative to the repo root). |
| `dir` | Every directory listed exists. |
| `any_file` | At least one of the files listed exists. |
| `contains` | The recognised file contains this text. |
| `matches` | The recognised file matches this Go regular expression. Use `(?m)` for `^` and `$` per line; quote it in single quotes, where `''` is a quote. |
| `script` | `reads: package-json`, and the named script runs once: it is there, not empty, not npm's "no test specified" placeholder, has no `--watch`, `--watchAll`, `-w` or `--fix`, and isn't a bare `vitest` (without `run` or `--run`). |
| `target` | `reads: makefile`, and the Makefile has every target listed. |

Unknown keys, unknown placeholders, a bad regular expression, a missing or
doubled `cmd`/`value` and a repeated `order` are errors;
`make check` loads every stack here and fails on one.

## Adding a stack

See "Add a stack" in [AGENTS.md](../AGENTS.md).
