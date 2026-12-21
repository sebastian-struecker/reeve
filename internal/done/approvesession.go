package done

import (
	"errors"
	"fmt"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// approveInSession is reeve approve --in-session. It keeps nothing itself:
// reeve's hook asked the human whether this exact command may run, and keeps
// the approval once it has run (PostToolUse), which only their yes allows.
// The command checks that it names what waits, so it fails, and the hook
// keeps nothing, when it doesn't.
func approveInSession(o ApproveOptions, t target, approved []state.Approval) (int, error) {
	if len(o.TestDeletes) > 0 {
		return ExitFail, errors.New("--in-session approves what reeve done left waiting, not --test-delete")
	}
	settings, err := config.Load(t.root)
	if err != nil {
		return ExitFail, err
	}
	if !settings.Approvals.InSession() {
		return ExitFail, errors.New("approvals on main isn't session; the human runs reeve approve in their terminal")
	}
	p, err := t.work.LoadPending(t.branch)
	if err != nil {
		return ExitFail, err
	}
	a, why := state.DecideSessionAsk(t.branch, t.tip, p, countedHere(t, approved))
	if why != "" {
		return ExitFail, errors.New(why)
	}
	if o.ID != a.ID || o.What != a.Summary {
		return ExitFail, fmt.Errorf("this isn't what waits on %s now; run exactly: %s", t.branch, a.Command)
	}
	fmt.Fprintf(o.Stdout, "reeve's hook keeps this approval if the human allowed this command in the session; then the next reeve done on %s pushes if all else passes.\n", t.branch)
	return ExitOK, nil
}
