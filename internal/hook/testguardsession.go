package hook

import (
	"fmt"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// With approvals: session, a test file main has is deleted only after the
// human allows it in the session, before any reeve done: the guard adds the
// deletion to what waits on the branch and names the one command that asks
// for all of it (sessionapprove.go), as reeve done does.

// testDeleteReason is the guard's answer for open, the test files the call
// would take away unapproved.
func testDeleteReason(c *call, open, targets []string, branch string) (string, error) {
	if branch == "" || !c.f.settings().Approvals.InSession() || !c.humanAsked() {
		return savePendingForApprovers(c, open, branch, reasonTestDelete(open, targets, branch))
	}
	a, why, err := c.f.waitTestDeletes(branch, open)
	if err != nil {
		return reasonTestDelete(open, targets, branch), err
	}
	if why != "" {
		return reasonTestDelete(open, targets, branch) + " Not in this session: " + why + ".", nil
	}
	return reasonTestDeleteSession(open, targets, branch, a), nil
}

// savePendingForApprovers: with approvers: on main, it writes the deletion
// to what waits on the branch, where reeve pending shows it to an approver.
func savePendingForApprovers(c *call, open []string, branch, reason string) (string, error) {
	if branch == "" || len(c.f.settings().Approvers) == 0 {
		return reason, nil
	}
	if _, _, err := c.f.waitTestDeletes(branch, open); err != nil {
		return reason, err
	}
	return reason + " Or an approver on main signs it: it waits in `reeve pending " + runx.ShellQuote(branch) + "`.", nil
}

// reasonTestDeleteSession names the command that asks the human in the
// session, and reeve approve in their terminal as the other way.
func reasonTestDeleteSession(open, targets []string, branch string, a state.SessionAsk) string {
	what, them, they := testDeleteWords(open)
	return fmt.Sprintf("reeve: %s. Deleting %s needs the human: say why %s should go, then ask them in this session: %s; "+
		"once it has run you may delete %s.\n  %s\n(Or they run `%s` in their terminal.)",
		what, them, they, a.Instruction(), them, a.Command, testDeleteApprove(targets, branch))
}

// waitTestDeletes keeps the deletions with what waits at the branch's tip,
// for reeve approve and the session ask.
func (r *Repo) waitTestDeletes(branch string, files []string) (state.SessionAsk, string, error) {
	items, err := r.testItems(files)
	if err != nil {
		return state.SessionAsk{}, "", err
	}
	p, approved, tip, err := r.sessionState(branch)
	if err != nil {
		return state.SessionAsk{}, "", err
	}
	p = state.WithWaiting(p, tip, items)
	if err := r.WorkDir().SavePending(branch, p); err != nil {
		return state.SessionAsk{}, "", err
	}
	a, why := state.DecideSessionAsk(branch, tip, p, r.counted(branch, approved))
	return a, why, nil
}

// testItems are deleting files, as main has them, in one git call.
func (r *Repo) testItems(files []string) ([]state.Item, error) {
	objs, err := gitx.MainFiles(r.root(), files)
	if err != nil {
		return nil, err
	}
	items := make([]state.Item, len(files))
	for i, f := range files {
		items[i] = state.TestItem(f, objs[i].Data)
	}
	return items, nil
}
