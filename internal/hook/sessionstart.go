package hook

import (
	_ "embed"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/provider"
)

// rules.md is the only copy of reeve's rules.
//
//go:embed rules.md
var rulesText string

// neutralLongCommand is for when no provider says how its tool runs a long command.
const neutralLongCommand = "and let it run for up to 10 minutes"

// Rules takes nil for an agent whose tool has no reeve plugin.
func Rules(p *provider.Provider) string {
	long, blocked, leave := neutralLongCommand, "Not allowed (reeve and git hooks catch some of these, so don't rely on being stopped)", ""
	if p != nil {
		blocked = "Blocked by the hooks"
		if p.LongCommand != "" {
			long = p.LongCommand
		}
		leave = leaveRule(p.LeaveWorktree)
	}
	return strings.NewReplacer("{long_command}", long, "{blocked}", blocked, "{leave_rule}\n", leave).Replace(rulesText)
}

// leaveRule is the rule for a tool that ties its session to a worktree: left
// tied to one reeve clean removed, the session can run nothing.
func leaveRule(how string) string {
	if how == "" {
		return ""
	}
	return "- Before this session moves on from a worktree, to start another session or to run `reeve clean` from the main checkout, leave it " + how + ".\n"
}

// sessionStart hands the agent the rules.
func sessionStart(c *call, _ *Repo) outcome {
	return outcome{res: addContext(Rules(c.provider()))}
}
