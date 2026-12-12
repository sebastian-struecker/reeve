package hook

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// With approvals: session, `reeve approve --in-session` is how an agent asks
// the human for an approval in its own session: the hook has the agent's
// tool ask them whether the command may run, and notes a ticket the command
// takes. It asks only for exactly the command DecideSessionAsk names, run
// alone, so what the human allows is what the command says.

// sessionGathered is what the decision needs from the repo and the provider.
type sessionGathered struct {
	on     bool   // approvals: session on main
	human  bool   // the provider puts an ask to a person now
	branch string // "" when detached or unknown
	ask    state.SessionAsk
	why    string // there is no ask, and why
}

// sessionApproval answers `reeve approve --in-session`; ok is false for any
// other command.
func sessionApproval(c *call, cmds []Cmd) (o outcome, ok bool) {
	if !slices.ContainsFunc(cmds, asksInSession) {
		return outcome{}, false
	}
	g, err := c.gatherSession()
	res := decideSession(c.in, g)
	if res.Ask != "" {
		t := state.SessionTicket{ID: g.ask.ID, Until: c.at.Add(state.TicketTTL)}
		if terr := c.f.saveTicket(g.branch, t); terr != nil {
			return outcome{res: deny("reeve: couldn't keep the approval for reeve approve; ask the human to run `reeve approve " + g.branch + "` in their terminal."), err: terr}, true
		}
	}
	return outcome{res: res, err: err}, true
}

func asksInSession(cmd Cmd) bool {
	return len(cmd.Words) > 1 && matchCommand(cmd.Words, "reeve approve") && slices.Contains(textx.FlagNames(cmd.Words[2:]), "in-session")
}

func (c *call) gatherSession() (sessionGathered, error) {
	p := c.provider()
	g := sessionGathered{
		on:     c.f.settings().Approvals.InSession(),
		human:  c.in.HumanAsked && p != nil && p.BlocksBefore,
		branch: c.f.branch(),
	}
	if !g.on || !g.human || g.branch == "" {
		return g, nil
	}
	var err error
	g.ask, g.why, err = c.f.sessionAsk(g.branch)
	if err != nil {
		g.why = "couldn't read what waits for approval"
	}
	return g, err
}

func decideSession(in *event.Call, g sessionGathered) *event.Result {
	terminal := fmt.Sprintf("Ask the human to run `reeve approve %s` in their terminal.", g.branch)
	switch {
	case !g.on:
		return deny("reeve: approvals on main isn't `session`, so the human approves in their terminal. " + terminal)
	case !g.human:
		return deny("reeve: this session can't put the question to the human now (in this permission mode the tool doesn't ask them). " + terminal)
	case g.branch == "":
		return deny("reeve: run it in the session's worktree, on its branch.")
	case g.why != "":
		return deny("reeve: " + g.why + ".")
	case strings.TrimSpace(in.Command) != g.ask.Command || !shownIs(in.Shown, g.ask.Summary):
		return deny(fmt.Sprintf("reeve: to ask the human in this session, run exactly this command, alone, described as `%s` or not at all:\n%s",
			g.ask.Summary, g.ask.Command))
	}
	return &event.Result{Ask: "reeve: " + g.ask.Summary}
}

// shownIs: every text the tool shows beside the command is empty or the summary.
func shownIs(shown []string, summary string) bool {
	for _, s := range shown {
		if s != "" && s != summary {
			return false
		}
	}
	return true
}

func (r *Repo) sessionAsk(branch string) (state.SessionAsk, string, error) {
	w := r.WorkDir()
	approved, err := w.LoadApprovals(branch)
	if err != nil {
		return state.SessionAsk{}, "", err
	}
	p, err := w.LoadPending(branch)
	if err != nil {
		return state.SessionAsk{}, "", err
	}
	tip, err := gitx.RevParse(r.root(), gitx.BranchRef(branch))
	if err != nil {
		return state.SessionAsk{}, "", err
	}
	a, why := state.DecideSessionAsk(branch, tip, p, approved)
	return a, why, nil
}

func (r *Repo) saveTicket(branch string, t state.SessionTicket) error {
	return r.WorkDir().SaveSessionTicket(branch, t)
}
