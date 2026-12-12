package hook

import (
	"fmt"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// With approvals: session, a test file main has is deleted only after the
// human allows it in the session, before any reeve done: the guard adds the
// deletion to what waits on the branch and names the one command that asks
// for all of it (sessionapprove.go), as reeve done does.

// testDeleteReason is the guard's answer for open, the test files the call
// would take away unapproved.
func testDeleteReason(c *call, open, targets []string, branch string) (string, error) {
	terminal := reasonTestDelete(open, targets, branch)
	if branch == "" || !c.f.settings().Approvals.InSession() || !c.humanAsked() {
		return terminal, nil
	}
	a, why, err := c.f.waitTestDeletes(branch, open)
	if err != nil || why != "" {
		return terminal, err
	}
	return reasonTestDeleteSession(open, a, terminal), nil
}

// reasonTestDeleteSession names the command that asks the human in the
// session, and keeps the terminal way as the fallback.
func reasonTestDeleteSession(open []string, a state.SessionAsk, terminal string) string {
	what, them := "`"+open[0]+"` is a test file on main", "it"
	if len(open) > 1 {
		what, them = fmt.Sprintf("this takes away %d test files main has: %s", len(open), fileList(open)), "them"
	}
	return fmt.Sprintf("reeve: %s. Deleting %s needs the human: say why %s should go, then ask them in this session: "+
		"run exactly this command, alone, described as `%s` or not at all; your tool asks them to allow it, and once it has run you may delete %s.\n  %s\n"+
		"(If they'd rather approve in their terminal: %s)",
		what, them, them, a.Summary, them, a.Command, strings.TrimPrefix(terminal, "reeve: "))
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
	a, why := state.DecideSessionAsk(branch, tip, p, approved)
	return a, why, nil
}

// testItems are deleting files, as main has them, in one git call.
func (r *Repo) testItems(files []string) ([]state.Item, error) {
	specs := make([]string, len(files))
	for i, f := range files {
		specs[i] = gitx.BranchRef(gitx.DefaultBranch) + ":" + f
	}
	objs, err := gitx.Objects(r.root(), specs...)
	if err != nil {
		return nil, err
	}
	items := make([]state.Item, len(files))
	for i, f := range files {
		items[i] = state.TestItem(f, objs[i].Data)
	}
	return items, nil
}
