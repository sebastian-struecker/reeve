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

// Rules takes nil for an agent whose tool has no reeve plugin; decisions is
// main's decisions: list.
func Rules(p *provider.Provider, decisions []string) string {
	long, blocked, leave := neutralLongCommand, "Not allowed (reeve and git hooks catch some of these, so don't rely on being stopped)", ""
	if p != nil {
		blocked = "Blocked by the hooks"
		if p.LongCommand != "" {
			long = p.LongCommand
		}
		leave = leaveRule(p.LeaveWorktree)
	}
	return strings.NewReplacer("{long_command}", long, "{blocked}", blocked, "{leave_rule}\n", leave, "{decision_rules}\n", decisionRules(decisions)).Replace(rulesText)
}

// leaveRule is the rule for a tool that ties its session to a worktree: left
// tied to one reeve clean removed, the session can run nothing.
func leaveRule(how string) string {
	if how == "" {
		return ""
	}
	return "- Before this session moves on from a worktree, to start another session or to run `reeve clean` from the main checkout, leave it " + how + ".\n"
}

// decisionRules are for a repo that keeps its decisions in files.
func decisionRules(files []string) string {
	if len(files) == 0 {
		return ""
	}
	return `- The human's decisions for this repo are in ` + "`" + strings.Join(files, "`, `") + "`" + ` (paths, folders or globs from the repo root). Read them before you plan or change code, and follow them.
- A decision is deep if undoing it after the merge would be risky or expensive. Before you make a deep one, at the start or in the middle of the work, ask the human and stop until they answer.
- Once they decide, add it to those files, under a heading for its area: the decision, "Because:" and the reason, and, if it may change, "Revisit when:". Add only what they decided; ` + "`reeve done`" + ` has them approve the text.
- A finding that the change goes against a decision (against-decision) is fixed in the code. If you think it shouldn't be, your reason goes to the human, who decides.
`
}

// sessionStart hands the agent the rules.
func sessionStart(c *call, _ *Repo) outcome {
	return outcome{res: addContext(Rules(c.provider(), c.f.settings().Decisions))}
}
