# Providers

A provider is an agent tool reeve works with. reeve is a CLI; a provider
connects one tool to it. This folder is for contributors: what a repo gets
from a provider, and how to work with a tool that has none, are in
[docs/other-agents.md](../docs/other-agents.md). Each provider is one
folder here:

```
<id>/
  provider.yaml   what reeve needs to know about the tool
  plugin/         the tool's plugin, holding no logic
```

reeve embeds every `provider.yaml` when it is built. The ID is the folder's
name, lowercase; a repo lists the ones it uses as `providers:` in
`.reeve/config.yaml`, and `reeve init --provider` takes them (several joined with
commas, or `none`).

| Folder | Tool | Plugin installed by |
|--------|------|---------------------|
| `claude/` | Claude Code | `reeve init --provider claude`, for this clone only |

## provider.yaml

| Key | Meaning |
|-----|---------|
| `name` | The tool's name, as messages and the README's Providers table show it. |
| `order` | A positive number, unique among the providers. Lower comes first in `reeve init`'s list. |
| `launch` | The command that starts the tool; `reeve start` run by a human prints `cd <worktree> && <launch>`. |
| `agent_env` | Environment variables the tool sets for the commands its agent runs. Any of them set means "an agent ran this": human-only flags and commands (`reeve approve`) are refused. |
| `agent_process` | The tool's program names (optional). reeve run below one of them counts as run by an agent, even with the `agent_env` variables unset: human-only flags and commands (`reeve approve`) are refused. |
| `events` | The hook events the plugin sends: `PreToolUse`, `PostToolUse`, `SessionStart`. |
| `blocks_before` | `true` when a `PreToolUse` answer can stop the tool call. Without it, the guards report after the call instead of blocking it. |
| `long_command` | How the agent runs a command that may take ten minutes, as reeve's rules say it: "Run it `<long_command>`". |
| `long_timeout` | How long `long_command` lets a command run, as a duration (`10m`). An agent's `reeve done` waits for `reeve approve` until 3 minutes before it ends; without it, `reeve done` doesn't wait (optional). |
| `enter_worktree` | How the agent moves its running session into a worktree, as a sentence naming `{path}` (optional). `reeve start` run by the agent prints its own tool's sentence (all of them when its environment names none) instead of the launch line; without it, the agent is told to run every command in the worktree. |
| `leave_worktree` | How the agent's session leaves a worktree it moved into, as the words that follow "leave it" (optional). `reeve start` asks the agent to leave an earlier worktree before it moves in, and the rules and `reeve clean` ask it to leave before it runs `reeve clean` from the main checkout. |
| `local_files` | Untracked files the plugin keeps in the repo (relative paths). `reeve start` copies them into a new worktree, `reeve clean` ignores an unchanged copy, `reeve remove` deletes them when they are left empty, and reeve's `.gitignore` block lists them. |
| `reviewers` | Default reviewers, as in `.reeve/config.yaml` (`id`, `run`, `lens`). Their IDs must be unique across all providers. |
| `bare_hook` | `true` for the provider a plain `reeve hook <event>`, with no `--provider`, is for. At most one provider sets it; Claude Code does, because its plugin called reeve that way before 0.3. |

## The driver

What can't be data is Go, in `internal/provider/<id>/`, registered in
`internal/provider`'s `drivers`:

- `Decode` reads one hook payload into `event.Call`; `Encode` writes
  `event.Result` in the tool's format.
- For `approvals: session`, `Decode` sets `HumanAsked` on a call only
  when an `Ask` answer to it is sure to reach the person now (Claude Code:
  a `PreToolUse` in the `default`, `acceptEdits` or `auto` permission
  mode), and puts in `Shown` any text the agent wrote that the tool's
  prompt shows beside the command (Claude Code: the Bash description).
  `Encode` then writes `Ask` as the tool's "ask the user". A driver that
  never sets `HumanAsked` never gets an `Ask`, and the agent's in-session
  approvals are refused; nor does a provider without `blocks_before`, or
  without `PostToolUse` in its `events`: reeve keeps the approval when
  the call the person allowed has run.
- `CheckInstall`, `Install`, `Uninstall` and `Enabled` run the tool's CLI
  to enable the plugin for one clone. Only layer 1 starts programs, so the
  driver does this itself.

## How a hook calls reeve

Each hook runs a short `sh` guard, then hands over to reeve:

```sh
command -v reeve >/dev/null 2>&1 || { echo 'reeve not on PATH; install reeve or disable the reeve plugin' >&2; exit 2; }
exec reeve hook --provider claude PreToolUse
```

Without reeve on PATH the hook fails with that message instead of a "command
not found". `PreToolUse` exits 2, which blocks the tool call; the other
events exit 1, which only reports.

`reeve hook` reads the payload on stdin, decides, writes the answer on stdout
in the tool's format and exits 0. Unknown events and payloads it can't
read are let through. `reeve hook <Event>` without `--provider` means
`claude`, for plugins older than 0.3.

The plugin's manifest version is the release version. The marketplace
that serves the Claude Code plugin is `.claude-plugin/marketplace.json` at
the root of this repo. Every install of reeve carries it and the plugins
in `share/reeve` (`scripts/share.sh` lays it out), and `reeve init` adds
that folder as Claude Code's `reeve` marketplace: Claude Code reads a
folder's plugin in place, so the plugin changes with the binary. Without
the folder (`go run`), `reeve init` adds the marketplace from GitHub.

## Add a provider

See "Add a provider" in [AGENTS.md](../AGENTS.md).
