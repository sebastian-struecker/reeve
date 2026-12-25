package done

import (
	"fmt"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/textx"
)

// recordApprovals gathers what the human approves, or with approvals: off
// notes it.
func (r *run) recordApprovals() error {
	r.recordAsks()
	if !r.settings.Approvals.Asks() {
		r.notes = append(r.notes, unaskedNotes(r.asks, r.testDeletes)...)
	}
	return nil
}

// unaskedNotes are the report's lines for what approvals: off doesn't ask.
func unaskedNotes(asks []ask, testDeletes []string) []string {
	var out []string
	if len(asks) > 0 {
		out = append(out, "changes to the checks, the rules or a protected file, not asked (approvals: off): "+textx.Printable(askDetails(asks)))
	}
	if n := len(testDeletes); n > 0 {
		out = append(out, fmt.Sprintf("this branch deletes %s main has, not asked (approvals: off): %s",
			testFileCount(n), textx.Printable(strings.Join(testDeletes, ", "))))
	}
	return out
}
