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
	long, blocked := neutralLongCommand, "Not allowed (reeve and git hooks catch some of these, so don't rely on being stopped)"
	if p != nil {
		blocked = "Blocked by the hooks"
		if p.LongCommand != "" {
			long = p.LongCommand
		}
	}
	return strings.NewReplacer("{long_command}", long, "{blocked}", blocked).Replace(rulesText)
}

// sessionStart hands the agent the rules.
func sessionStart(c *call, _ *Repo) outcome {
	return outcome{res: addContext(Rules(c.provider()))}
}
