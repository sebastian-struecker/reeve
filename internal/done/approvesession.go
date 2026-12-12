package done

import (
	"errors"
	"fmt"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// errNoTicket: the hook keeps a ticket only when the agent's tool puts the
// command to the human; without one nobody was asked.
var errNoTicket = errors.New("the human wasn't asked about this in the session: run the command in the agent's session, as `reeve done` names it, " +
	"so its tool asks them; or the human runs reeve approve in their terminal")

// approveInSession is reeve approve --in-session: it keeps the approval the
// human gave in the agent's session, for exactly the session ask the hook
// put to them.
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
	a, why := state.DecideSessionAsk(t.branch, t.tip, p, approved)
	if why != "" {
		return ExitFail, errors.New(why)
	}
	if o.ID != a.ID || o.What != a.Summary {
		return ExitFail, fmt.Errorf("this isn't what waits on %s now; run exactly: %s", t.branch, a.Command)
	}
	if ok, err := t.work.TakeSessionTicket(t.branch, a.ID, o.Now()); err != nil {
		return ExitFail, err
	} else if !ok {
		return ExitFail, errNoTicket
	}
	waiting := state.Unapproved(p.Items, approved)
	if err := t.work.SaveApprovals(t.branch, withApprovals(approved, waiting, o.Now().Format("2006-01-02 15:04"), state.ViaSession)); err != nil {
		return ExitFail, err
	}
	fmt.Fprintf(o.Stdout, "Approved %d %s in the session. The next reeve done on %s pushes if all else passes.\n",
		len(waiting), textx.Plural(len(waiting), "item", "items"), t.branch)
	return ExitOK, nil
}
