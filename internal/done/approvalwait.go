package done

import (
	"fmt"
	"time"
)

// Waiting for the approval: when the push lacks only what the human
// approves, an agent's reeve done keeps what waits for reeve approve and
// reads the approvals until they hold for all of it or the wait is over.
// The wait ends within the agent's tool call, so the agent hears either way.

const (
	pollEvery = 2 * time.Second
	minWait   = 30 * time.Second // less left isn't worth asking the human for
)

// approvalDeadline is when the wait ends, wait after reeve done started;
// waits is false for no wait or one too short.
func approvalDeadline(started, now time.Time, wait time.Duration) (deadline time.Time, waits bool) {
	deadline = started.Add(wait)
	return deadline, wait > 0 && deadline.Sub(now) >= minWait
}

// pollApprovals: true once the approvals hold for all that waits.
func (r *run) pollApprovals(deadline time.Time) bool {
	r.savePending()
	for r.d.now().Before(deadline) {
		r.d.sleep(pollEvery)
		approved, err := loadApprovals(r.work, r.branch)
		if err != nil {
			fmt.Fprintf(r.o.Stderr, "reeve done: %v\n", err)
			return false
		}
		if len(unapproved(r.pendingItems(), approved)) == 0 {
			r.approved = approved
			return true
		}
	}
	return false
}
