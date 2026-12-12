package flow

import (
	"fmt"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
)

const configHeader = `# reeve settings for this repo. reeve reads them from main; anything not set
# here comes from reeve's defaults.
`

const commandsComment = `# The repo's checks: reeve done runs each line of test, lint and audit
# (a {dir, run} line in that folder, any other from the repo root), and
# format_check after each edit ({file} is the edited file). reeve start
# runs setup in each new worktree, such as installing dependencies. An
# agent can draft them with reeve commands; reeve runs each before it
# writes them here.
commands:
`

const testsComment = `# The test files, as globs from the repo root: an agent deleting one that
# main has needs the human.
`

// noReviewers is written when init was told to go without review.
const noReviewers = `# No reviewer: reeve done reviews nothing. Set reviewers: to a command
# that reads the brief on stdin and prints findings as JSON to review.
reviewers: []
`

func renderConfig(r initReport) (string, error) {
	tests, err := testsBlock(r.tests)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(configHeader)
	b.WriteString(config.VersionLine())
	fmt.Fprintf(&b, "providers: [%s]\n", strings.Join(r.chosen, ", "))
	if r.noReview {
		b.WriteString(noReviewers)
	}
	b.WriteString(commandsComment)
	if tests != "" {
		b.WriteString(testsComment)
		b.WriteString(tests)
	}
	return b.String(), nil
}
