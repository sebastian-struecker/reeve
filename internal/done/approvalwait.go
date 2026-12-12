package done

import (
	"fmt"
	"time"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// Waiting for the approval: when the push lacks only what the human
// approves, an agent's reeve done keeps what waits for reeve approve and
// reads the approvals until they hold for all of it or the wait is over.
// The wait ends before the agent's tool call does, so the agent hears either way.

const (
	pollEvery = 2 * time.Second
	minWait   = 30 * time.Second // less left isn't worth asking the human for
)

// canWait: there is a deadline, with enough time left.
func canWait(until, now time.Time) bool {
	return !until.IsZero() && until.Sub(now) >= minWait
}

// awaitApproval waits until the deadline; done is false when the run
// should end as one that waits for the human.
func (r *run) awaitApproval(until time.Time) (code int, done bool) {
	from := r.d.now()
	ok, err := r.pollApprovals(until)
	switch {
	case err != nil:
		fmt.Fprintf(r.o.Stderr, "reeve done: can't read the approvals: %v\n", err)
		return 0, false
	case !ok:
		fmt.Fprintf(r.o.Stdout, "No approval by %s. %s\n", until.Format("15:04"), approveHint(r.branch, until, false))
		return 0, false
	}
	if moved := r.branchMoved(); moved != "" {
		r.record(Step{Name: approvalStep, Status: Failed, Note: moved})
		fmt.Fprintf(r.o.Stderr, "reeve done: %s; run reeve done again to check it\n", moved)
		return ExitFail, true
	}
	r.record(Step{Name: approvalStep, Status: OK, Note: "approved by you while reeve done waited", Took: r.d.now().Sub(from)})
	r.settleTestFiles()
	return r.push(), true
}

// pollApprovals: true once the approvals hold for all that waits.
func (r *run) pollApprovals(until time.Time) (bool, error) {
	for r.d.now().Before(until) {
		r.d.sleep(pollEvery)
		approved, err := r.work.LoadApprovals(r.branch)
		if err != nil {
			return false, err
		}
		if len(state.Unapproved(r.items(), approved)) == 0 {
			r.approved = approved
			return true, nil
		}
	}
	return false, nil
}

// branchMoved: the push sends the branch as it is, which must still be what
// was checked; reeve approve refuses a moved branch, but a commit can come after.
func (r *run) branchMoved() string {
	if tip, err := gitx.RevParse(r.root, gitx.BranchRef(r.branch)); err != nil || tip != r.headSHA {
		return r.branch + " moved while reeve done waited"
	}
	return ""
}

// settleTestFiles brings the test files step up to the approval, for the
// report. It is the only step that waits for an approval: a possible
// secret fails its step before the run gets here. A new kind of item whose
// step waits needs settling here too.
func (r *run) settleTestFiles() {
	for i := range r.steps {
		if r.steps[i].Name == testFilesStep && r.steps[i].Status == Wait {
			r.testFilesStep(&r.steps[i])
		}
	}
}
