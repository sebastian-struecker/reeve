package done

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/secrets"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

func askItems(asks []ask) []state.Item {
	var out []state.Item
	for _, a := range asks {
		out = append(out, state.Item{Kind: state.ItemAsk, Part: a.Part, Shown: a.Detail, Key: state.ApprovalKey(state.ItemAsk, a.Key),
			Terminal: a.Terminal, Signable: a.Signable, Summary: textx.PrintableLine(a.Detail), Run: a.Run, Unsignable: a.Unsignable})
	}
	return out
}

// testItems: an approval holds for the file as main has it.
func testItems(deletes []string, onMain map[string][]byte) []state.Item {
	var out []state.Item
	for _, f := range deletes {
		out = append(out, state.TestItem(f, onMain[f]))
	}
	return out
}

func secretItems(hits []secrets.Hit) []state.Item {
	var out []state.Item
	for _, h := range hits {
		out = append(out, state.Item{Kind: state.ItemSecret, Part: h.File, Shown: h.String(), Key: secretKey(h),
			Signable: true, Summary: secretSummary(h)})
	}
	return out
}

// secretSummary leaves the line number out, as secretKey does, so a signed
// approval holds where the line moves.
func secretSummary(h secrets.Hit) string {
	return textx.PrintableLine("possible secret (" + h.Pattern + ") in " + h.File)
}

// secretKey leaves the line number out: the same line, moved, is the same
// false positive.
func secretKey(h secrets.Hit) string {
	return state.ApprovalKey(state.ItemSecret, h.File, h.Pattern, h.Sum)
}

// items are what the push needs approved: the asks and test deletions only
// with approvals: ask, a possible secret always.
func (r *run) items() []state.Item {
	var out []state.Item
	if r.settings.Approvals.Asks() {
		out = append(askItems(r.asks), testItems(r.testDeletes, r.testsOnMain)...)
	}
	return append(out, secretItems(r.secretHits)...)
}

// waiting is what still needs the human before the push.
func (r *run) waiting() []state.Item { return state.Unapproved(r.items(), r.approved) }

func (r *run) needsApproval() bool { return len(r.waiting()) > 0 }

const approvalStep = "approval"

// parts names what is approved: "the change to Makefile and deleting 2 test files".
func parts(items []state.Item) string {
	var asks []string
	var tests, secrets int
	for _, it := range items {
		switch it.Kind {
		case state.ItemAsk:
			asks = append(asks, it.Part)
		case state.ItemTest:
			tests++
		case state.ItemSecret:
			secrets++
		}
	}
	var out []string
	if len(asks) > 0 {
		out = append(out, strings.Join(asks, ", "))
	}
	if tests > 0 {
		out = append(out, "deleting "+testFileCount(tests))
	}
	if secrets > 0 {
		out = append(out, fmt.Sprintf("%d possible %s", secrets, textx.Plural(secrets, "secret", "secrets")))
	}
	return strings.Join(out, " and ")
}

// waitForYou ends a run that passed but for what only the human may
// approve: it names the command that approves it and, for an agent's run,
// waits for it (approvalwait.go). Exit 3 when no approval came.
func (r *run) waitForYou() int {
	s := Step{Name: approvalStep, Status: Wait, Note: "needs you"}
	a, why := r.sessionAsk()
	if a.Command != "" { // the agent asks; waiting would hold it up
		fmt.Fprint(r.o.Stdout, needsYouText(s, r.held, parts(r.waiting()), sessionHint(a, r.branch)))
		r.steps = append(r.steps, s)
		return ExitNeedsYou
	}
	until, waits := r.o.ApprovalUntil, canWait(r.o.ApprovalUntil, r.d.now())
	hint := approveHint(r.branch, until, waits) + sessionOffNote(r.o.Agent, r.settings.Approvals, r.waiting()) + notInSession(why) +
		approverNote(len(r.settings.Approvers) > 0, r.waiting(), r.branch)
	fmt.Fprint(r.o.Stdout, needsYouText(s, r.held, parts(r.waiting()), hint))
	if waits {
		r.savePending() // for reeve approve, now
		if code, done := r.awaitApproval(until); done {
			return code
		}
	}
	r.steps = append(r.steps, s)
	return ExitNeedsYou
}

// needsYouText is the approval step's line, then the verdict held for it,
// then what the human has to approve and how.
func needsYouText(s Step, held []string, what, hint string) string {
	var b strings.Builder
	printStep(&b, s)
	printLines(&b, held)
	fmt.Fprintf(&b, "Needs you: %s to approve. %s\n", what, hint)
	return b.String()
}

func approveHint(branch string, deadline time.Time, waits bool) string {
	if waits {
		return fmt.Sprintf("The human runs `reeve approve %s` in their terminal; reeve done waits for it until %s, then pushes.", branch, deadline.Format("15:04"))
	}
	return fmt.Sprintf("The human runs `reeve approve %s` in their terminal; then run reeve done again.", branch)
}

// sessionOffNote tells an agent that approvals: session would let it ask for
// this in its session, so it can tell the human, who alone sets it on main.
func sessionOffNote(agent bool, a config.Approvals, items []state.Item) string {
	if !agent || a.InSession() || slices.ContainsFunc(items, func(it state.Item) bool { return it.Terminal }) {
		return ""
	}
	return " (With `approvals: session` in .reeve/config.yaml on main, you could ask the human for this in the session instead; only the human sets that, on main.)"
}

// approverNote: with approvers: on main, one of them may sign what a
// signature may approve, and reeve done counts it while it waits too.
func approverNote(approvers bool, items []state.Item, branch string) string {
	if !approvers || !slices.ContainsFunc(items, func(it state.Item) bool { return it.Signable }) {
		return ""
	}
	return " (Or an approver on main signs it: `reeve pending --json " + branch + "` shows the statement, `reeve approve --signed` keeps the signature.)"
}

// sessionAsk is what the agent may ask the human for in its session, with
// approvals: session, or why it may not; neither for any other run.
func (r *run) sessionAsk() (state.SessionAsk, string) {
	if !r.o.Agent || !r.settings.Approvals.InSession() {
		return state.SessionAsk{}, ""
	}
	return state.DecideSessionAsk(r.branch, r.headSHA, state.Pending{Head: r.headSHA, Items: r.waiting()}, nil)
}

// notInSession says why an agent with approvals: session can't ask.
func notInSession(why string) string {
	if why == "" {
		return ""
	}
	return " (Not in the session: " + why + ".)"
}

func sessionHint(a state.SessionAsk, branch string) string {
	return fmt.Sprintf("Ask the human in this session: %s. Then run reeve done again. (Or the human runs `reeve approve %s` in their terminal.)\n  %s",
		a.Instruction(), branch, a.Command)
}

func printLines(w io.Writer, lines []string) {
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}

// view is what reeve approve shows before its question.
func view(items []state.Item) string {
	var b strings.Builder
	for _, sec := range []struct{ kind, title string }{
		{state.ItemAsk, "Changes to the checks, the rules or a protected file:"},
		{state.ItemTest, "Test files main has that this branch deletes or renames away:"},
		{state.ItemSecret, "Possible secrets this branch adds (approve only false positives):"},
	} {
		first := true
		for _, it := range items {
			if it.Kind != sec.kind {
				continue
			}
			if first {
				fmt.Fprintf(&b, "\n%s\n", sec.title)
				first = false
			}
			fmt.Fprintf(&b, "  %s\n", textx.Printable(it.Shown))
		}
	}
	return b.String()
}

// approvedRecords are the report's lines for the items an approval holds for.
func approvedRecords(items []state.Item, approved []state.Approval) []string {
	var out []string
	for _, it := range items {
		if a, ok := state.Holding(approved, it); ok {
			out = append(out, fmt.Sprintf("%s: approved %s at %s", textx.Printable(it.Shown), approvedHow(a), a.When))
		}
	}
	return out
}

func approvedHow(a state.Approval) string {
	switch {
	case a.Via == state.ViaSession:
		return "in the agent's session"
	case a.SignedBy() != "":
		return "by " + a.SignedBy()
	}
	return "with reeve approve"
}
