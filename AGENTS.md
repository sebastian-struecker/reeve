# reeve: notes for agents and contributors

reeve is the quality gate for coding agents: a Go CLI plus a thin plugin
per agent tool it works with. See [README.md](README.md) for what it does
and [ARCHITECTURE.md](ARCHITECTURE.md) for the packages.

## Build and test

```sh
make check      # goimports, go vet, staticcheck, golangci-lint, deadcode, all tests, manifest validation
make fmt        # format the Go files and sort their imports
make test-unit  # the unit tests only (go test -short), a few seconds
make vuln       # govulncheck (CI runs it; needs vuln.go.dev)
make build      # dist/bin/reeve
make install    # into ~/.local (PREFIX=… to change)
```

Test only the smallest set a change needs: the packages it touches
(`go test ./internal/x/`) and the scripts that cover it
(`go test ./cmd/reeve/ -run 'TestScripts/name$'`). Run the full suite
(`make check`) only when the work is ready for a pull request, if it is
needed then; it must be green before the PR opens.

## Testing

reeve follows the testing pyramid:

- **Unit tests** are most of the suite. They test small pure functions
  (data in, data out, no git, file system, processes, clock or
  environment), table-driven, one behaviour per case, with
  `t.Parallel()`.
- **Integration tests** cross a real boundary (git, the file system,
  another program, a provider's wire format) that unit tests of the
  parts can't show. Each starts with `testenv.Integration(t)` and a
  one-line comment naming the boundary; `go test -short` skips them.
- **End-to-end scripts** (`cmd/reeve/testdata/script/`) cover user
  journeys and contracts with the outside world only. A new behaviour
  gets a unit test, not a script line.

- **Fuzz tests** (`Fuzz…`) hold a rule for any input, where a mistake is
  serious: the approval checks (`internal/state`) and the command guards
  (`internal/hook`). `go test` runs only their seeds; after changing that
  code, search further:
  `go test ./internal/hook/ -run '^$' -fuzz FuzzGuardSeesThroughDisguise -fuzztime 1m`.

To make code testable this way, split each step into gather (I/O), a
pure decide or render, and apply (I/O). Pass dependencies in (a field
on the options or runner, or a parameter); never a package-level var
that tests swap. Read the environment in `cmd/reeve` and pass it down.
`internal/testenv` isolates a package's tests (`testenv.Main`) and
builds their repos (`Repo`, `Git`, `Write`, `Stub`).

## Layout

- `cmd/reeve/`: the CLI; `testdata/script/` holds the end-to-end scripts.
- `internal/…`: the packages, in four layers (ARCHITECTURE.md).
- `providers/<id>/`: each agent tool reeve works with, as a `provider.yaml`
  and its plugin; `.claude-plugin/marketplace.json` serves the Claude
  Code one.
- `stacks/`: the stacks reeve recognises, embedded into the binary.
- `docs/`: the user guides the README links to (config, hooks, stacks,
  other agents); the READMEs in `stacks/` and `providers/` are for
  contributors.
- `scripts/`: the release scripts; CONTRIBUTING.md says how a release
  works.

## Rules

- **Layers:** a package imports only from its own layer or below, and
  only layer 1 starts other programs (`os/exec`). `internal/archtest`
  enforces this; a new package needs a layer there and a row in
  ARCHITECTURE.md.
- **Tests never call the real Claude.** Reviewers are faked through the
  reviewer list, and `claude` is a stub on PATH. Never install the plugin
  or add the marketplace in your real `~/.claude/`; to try the plugin with
  a real agent, use `claude --plugin-dir ./providers/claude/plugin`.
- **Config versions in tests:** tests check behaviour, so they never name
  the config version. Go tests start a config with `config.VersionLine()`
  (or use `config.Version`); scripts write `version: $CONFIG_VERSION` in
  their files and match `$CONFIG_VERSION`. The current version's number
  appears only below config's layer, which can't ask for it.
- **YAML:** use `go.yaml.in/yaml/v3`, never the archived
  `gopkg.in/yaml.v3`.
- **Commits:** [Conventional Commits](https://www.conventionalcommits.org/),
  as CONTRIBUTING.md describes: `refactor(gitx): …`, `feat(done): …`.
- **Git:** only `internal/gitx` runs git, through its typed functions; add
  one there rather than building git arguments elsewhere.
- **Changelog:** a change users would notice gets a line under
  "Unreleased" in CHANGELOG.md.
- **Comments:** short, and only where they add something: a reason, a
  constraint, a surprising case. Don't restate the code.
- **Function size:** a non-test function does one thing and stays within 40
  lines; `internal/archtest` fails on a longer one. Split it into
  gather, decide and apply.
- **File size:** a file past about 400 lines usually holds two things.
  Split it by what each part does, in a commit that only moves code.

## Extending reeve

### Add a stack

1. Add `stacks/<id>/stack.yaml`, as in [stacks/README.md](stacks/README.md):
   its name, its `order`, the file it is recognised by (`detect`), its
   dependency files, its test file globs and the folders its tools
   rebuild. No Go change; a stack holds no commands.
2. With `detect`: add a fixture repo under `internal/stacks/testdata/<id>/`
   holding the detect file. With dependency files: add them to the list in
   `TestDependencyFiles`.
3. Add the id to the order in `TestShippedStacks`; `make check` loads and
   validates every shipped stack.
4. Add a row to the table in `docs/stacks.md`, in the stacks' order (a
   test checks it).

### Add a provider

A provider is data plus a small driver; [providers/README.md](providers/README.md)
describes both.

1. `providers/<id>/provider.yaml`: the tool's name, order, launch
   command, agent environment variables and process names, context
   limit, hook events, whether a `PreToolUse` answer can block, local
   files and default reviewers. `make check` loads and
   validates it.
2. `providers/<id>/plugin/`: the tool's plugin, whose hooks run
   `reeve hook --provider <id> <Event>` behind the PATH guard.
3. `internal/provider/<id>/`: the driver. `Decode` and `Encode` translate
   the tool's hook payload and answer; `CheckInstall`, `Install`,
   `Uninstall` and `Enabled` run the tool's CLI for one clone. Register it
   in `drivers` in `internal/provider/provider.go`, and add the package to
   the layers in `internal/archtest/arch_test.go` and to `ARCHITECTURE.md`.
4. Add a row to the Providers table in `README.md`, in the providers'
   order (a test checks it).

`reeve init`, `reeve remove`, `reeve start`, `reeve clean`, the `.gitignore` block,
the drift check and the reviewer defaults read the providers, so they
need no change. `internal/providertest` is a fake second provider; the
`providers.txtar` script runs reeve with it alone and beside Claude Code.

Some pieces still know only Claude Code, so a second plugin needs them
extended too:

- The release version is the Claude plugin's `plugin.json` version
  (`scripts/release-version.sh`), and `make release-pr` bumps only that
  file. Bump the new plugin's version in the same commit.
- `make validate` runs `claude plugin validate` on the Claude plugin and
  the marketplace (`.claude-plugin/marketplace.json`), which serves only
  that plugin. Add the new tool's own validation, if it has one.
- Tests never run the real tool: the scripts put `fakeClaude`
  (`cmd/reeve/fakeclaude_test.go`) on PATH as `claude`, and the driver's
  tests use `internal/provider/claude/testdata/claude`. Add fakes for the
  new tool's CLI in both places.
