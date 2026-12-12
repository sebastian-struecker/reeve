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
// the human for an approval in its own session: at PreToolUse the hook has
// the agent's tool ask them whether the command may run, and notes a ticket
// for that session and command; at PostToolUse, which comes only for a call
// that ran, it keeps the approval for the call the ticket names. It asks
// only for exactly the command DecideSessionAsk names, run alone, so what
// the human allows is what the command says. The command keeps nothing: run
// any other way, unasked, it approves nothing.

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
		t := state.SessionTicket{ID: g.ask.ID, Session: c.sessionKey(), Command: g.ask.Command, Until: c.at.Add(state.TicketTTL)}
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
		on: c.f.settings().Approvals.InSession(),
		// Only a tool that blocks before a call and reports it after can
		// ask, and then keep the answer.
		human:  c.in.HumanAsked && p != nil && p.BlocksBefore && slices.Contains(p.Events, event.PostToolUse),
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

// sessionPost keeps the approval the human gave: the call that ran is the
// one the hook asked them about, in this session.
func sessionPost(c *call) outcome {
	if !slices.ContainsFunc(effective(ParseCommands(c.in.Command)), asksInSession) {
		return outcome{}
	}
	branch := c.f.branch()
	if branch == "" || !c.f.settings().Approvals.InSession() {
		return outcome{}
	}
	t, err := c.f.loadTicket(branch)
	if err != nil || !t.Matches(c.sessionKey(), c.in.Command, c.at) {
		return outcome{err: err}
	}
	if err := c.f.dropTicket(branch); err != nil {
		return outcome{err: err}
	}
	n, err := c.f.keepSessionApproval(branch, t.ID, c.at.Format("2006-01-02 15:04"))
	if err != nil || n == 0 {
		return outcome{err: err}
	}
	return outcome{res: addContext(fmt.Sprintf("reeve: the human approved %d %s in the session; run reeve done again.", n, textx.Plural(n, "item", "items")))}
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

func (r *Repo) loadTicket(branch string) (state.SessionTicket, error) {
	return r.WorkDir().LoadSessionTicket(branch)
}

func (r *Repo) dropTicket(branch string) error { return r.WorkDir().DropSessionTicket(branch) }

// keepSessionApproval approves what waits on branch, if it is still what the
// session ask with id named; it returns how many items it approved.
func (r *Repo) keepSessionApproval(branch, id, when string) (int, error) {
	w := r.WorkDir()
	approved, err := w.LoadApprovals(branch)
	if err != nil {
		return 0, err
	}
	p, err := w.LoadPending(branch)
	if err != nil {
		return 0, err
	}
	tip, err := gitx.RevParse(r.root(), gitx.BranchRef(branch))
	if err != nil {
		return 0, err
	}
	if a, why := state.DecideSessionAsk(branch, tip, p, approved); why != "" || a.ID != id {
		return 0, nil
	}
	waiting := state.Unapproved(p.Items, approved)
	return len(waiting), w.SaveApprovals(branch, state.WithApprovals(approved, waiting, when, state.ViaSession))
}
