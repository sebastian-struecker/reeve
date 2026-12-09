// Package claude is reeve's Claude Code provider: it runs the claude CLI and
// speaks the hook wire format.
//
// Facts from the hooks docs (https://code.claude.com/docs/en/hooks) and from
// recorded payloads, for Claude Code 2.1.334:
//   - tool_input.file_path is always absolute. NotebookEdit's notebook_path
//     and MultiEdit's file_path are unverified, so they are read defensively.
//   - A PreToolUse reason reaches Claude only for "deny".
//   - additionalContext over 10,000 characters is saved to a file with a
//     2,000-character preview.
//   - PostToolUse "decision": "block" adds the reason next to the tool result.
//   - Exit 2 blocks. reeve always exits 0, so a reeve bug never blocks a call; the
//     plugin's guard exits 2 on PreToolUse when reeve is missing, 1 otherwise.
//
// testdata/*.json were recorded with that version in a throwaway repo, paths
// rewritten to /tmp/reeve-scratch/repo1 and /Users/dev.
package claude
