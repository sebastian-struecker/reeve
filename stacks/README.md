# Stacks

This folder holds the stacks reeve recognises, one per folder, as
`<id>/stack.yaml`. It is for contributors adding or changing a stack; how a
repo uses them is in [docs/stacks.md](../docs/stacks.md).

A stack definition says what a kind of project looks like:

- the file it is recognised by (`detect`), so `reeve init` can name it
  and `reeve commands` can want a test and a lint line for it;
- its dependency files, which decide whether an audit blocks and when the
  reviewers are asked about new dependencies;
- its test files, which `reeve init` writes to `tests:` and a branch may
  not delete without the human;
- the folders its tools rebuild, which don't keep a merged worktree from
  `reeve clean`.

It holds no commands: an agent drafts those with `reeve commands`, from
the repo's own CI and build files ([docs/stacks.md](../docs/stacks.md)).

reeve embeds the stacks when it is built, so adding one means adding a
folder and rebuilding; no Go change. The id is the folder's name,
lowercase; the stack's fixture repo for the tests is
`internal/stacks/testdata/<id>/`.

## Locations

A stack is recognised at a **location**: the repo root, or a top-level
folder whose name doesn't start with `.`, that isn't `node_modules`,
`vendor`, `testdata` or `buildSrc`, and that git doesn't ignore. One of
its `detect` files must be there, as a file. At the root its key is the id
(`go`); in a folder it is `<id>@<folder>` (`node@web`).

## stack.yaml

```yaml
name: Python                   # shown in docs/stacks.md's table
order: 40                      # unique; lower is listed first
files: [pyproject.toml, uv.lock, poetry.lock]
rebuilt: [.venv, __pycache__]
tests: ["**/test_*.py"]        # its test files
detect: pyproject.toml         # or a list: the first that exists
```

### Stack keys

| Key | Meaning |
|-----|---------|
| `name` | The stack's name, as the table in docs/stacks.md lists it. |
| `order` | A positive number, unique among the stacks. Lower is listed first. The shipped stacks use steps of 10, so a new one fits between two. |
| `files` | Its dependency files, by base name. |
| `rebuilt` | Folders its tools fill and can fill again (`node_modules`, `target`), by name, at any depth. When git ignores one as a whole (none of its files tracked), `reeve clean` deletes it with a merged session's worktree instead of keeping the worktree for it; an ignored file in a folder that also holds tracked files still keeps it. The names count in every repo, whatever its stacks, so list only folders that hold build output. |
| `tests` | Its test files, as doublestar globs from the repo root (`**/*_test.go`). `reeve init` writes them to the repo's `tests:`. A pattern that matches files of many kinds (`**`, `*/**`, `**/*.*`) is refused. |
| `detect` | The file, or a list of files, that makes a location this stack; the first that exists is the one recognised, which `reeve init` and `reeve commands` show. Without `detect` the stack only brings its `files` and `rebuilt`; `tests` needs `detect`. |

Unknown keys, a bad test glob or rebuilt name, and a repeated `order` are
errors; `make check` loads every stack here and fails on one.

## Adding a stack

See "Add a stack" in [AGENTS.md](../AGENTS.md).
