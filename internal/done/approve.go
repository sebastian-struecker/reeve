package done

import (
	"fmt"
	"io"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// pending is what the approval covers: the branch's changes that weaken
// main's checks, the test files main
// has that it deletes (none of these with approvals: off) and, at strict,
// the high-severity findings the agent declines.
type pending struct {
	asks        []ask
	testDeletes []string // main's test files the branch deletes or renames away
	declines    []review.Finding
	answers     map[string]string // the declines' reasons
}

func (r *run) pending() pending {
	var p pending
	if r.settings.Approvals.Asks() {
		p.asks, p.testDeletes = r.asks, r.testDeletes
	}
	if r.settings.Level.DeclineApproval() {
		p.declines, p.answers = highDeclined(r.findings, r.answers), r.answers
	}
	return p
}

func (r *run) needsApproval() bool { return r.pending().any() }

func (p pending) any() bool {
	return len(p.asks)+len(p.testDeletes)+len(p.declines) > 0
}

const approvalStep = "approval"

// parts names what is approved: "the change to Makefile", "deleting 2 test files".
func (p pending) parts() string {
	var parts []string
	if len(p.asks) > 0 {
		parts = append(parts, askList(p.asks))
	}
	if n := len(p.testDeletes); n > 0 {
		parts = append(parts, "deleting "+testFileCount(n))
	}
	if n := len(p.declines); n > 0 {
		parts = append(parts, fmt.Sprintf("declining %d high-severity %s", n, textx.Plural(n, "finding", "findings")))
	}
	return strings.Join(parts, " and ")
}

// approve asks one y/N for everything pending once all else passed. Without
// a terminal it keeps the run for a rerun from one and returns exit 3. ok
// means the run may go on to the push.
func (r *run) approve() (code int, ok bool) {
	p := r.pending()
	if !r.o.TTY {
		s := Step{Name: approvalStep, Status: Wait, Note: "needs a terminal"}
		r.steps = append(r.steps, s)
		fmt.Fprint(r.o.Stdout, needsYouText(s, r.held, p.parts()))
		return ExitNeedsYou, false
	}
	printLines(r.o.Stdout, r.held)
	fmt.Fprint(r.o.Stdout, p.view())
	prompt := fmt.Sprintf("Approve %s? [y/N] ", p.parts())
	s, refused := approvalDecision(runx.Ask(r.stdin(), r.o.Stdout, prompt))
	r.record(s)
	if refused != "" {
		fmt.Fprintln(r.o.Stderr, refused)
		return ExitFail, false
	}
	r.approvals = append(r.approvals, p.records(r.d.now().Format("2006-01-02 15:04"))...)
	r.declinesApproved = len(p.declines) > 0
	return ExitOK, true
}

// needsYouText is the approval step without a terminal: its line, then the
// verdict held for it, then what the human has to approve.
func needsYouText(s Step, held []string, what string) string {
	var b strings.Builder
	printStep(&b, s)
	printLines(&b, held)
	fmt.Fprintf(&b, "Needs you: %s to approve. Run `reeve done` in your terminal.\n", what)
	return b.String()
}

func printLines(w io.Writer, lines []string) {
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}

// view is what is shown before the prompt.
func (p pending) view() string {
	var b strings.Builder
	if len(p.asks) > 0 {
		b.WriteString("\nChanges to what the checks run:\n")
		for _, a := range p.asks {
			fmt.Fprintf(&b, "  %s\n", printable(a.Detail))
		}
	}
	if len(p.testDeletes) > 0 {
		b.WriteString("\nTest files main has that this branch deletes or renames away:\n")
		for _, f := range p.testDeletes {
			fmt.Fprintf(&b, "  %s\n", printable(f))
		}
	}
	if len(p.declines) > 0 {
		b.WriteString("\nHigh-severity findings the agent declines to fix:\n")
		for _, f := range p.declines {
			fmt.Fprintf(&b, "  %s\n    Not fixing: %s\n", printable(f.String()), oneLine(p.answers[f.ID]))
		}
		b.WriteString("Approving pushes with them unfixed; the pull request snippet says you approved it.\n")
	}
	return b.String()
}

// approvalDecision is the step for the answer, and for a no the message
// saying nothing was pushed.
func approvalDecision(answer string) (s Step, refused string) {
	if runx.Yes(answer) {
		return Step{Name: approvalStep, Status: OK, Note: "approved"}, ""
	}
	return Step{Name: approvalStep, Status: Failed, Note: "not approved"}, "reeve done: the changes weren't approved, so nothing was pushed"
}

// records are the report's lines for an approval given at when.
func (p pending) records(when string) []string {
	var out []string
	if len(p.asks) > 0 {
		out = append(out, fmt.Sprintf("%s on the terminal at %s: %s", asksApproved, when, printable(askDetails(p.asks))))
	}
	if n := len(p.testDeletes); n > 0 {
		out = append(out, fmt.Sprintf("deleting %s approved on the terminal at %s: %s", testFileCount(n), when, printable(strings.Join(p.testDeletes, ", "))))
	}
	if len(p.declines) > 0 {
		var ids []string
		for _, f := range p.declines {
			ids = append(ids, fmt.Sprintf("%s (%s)", f.ID, oneLine(p.answers[f.ID])))
		}
		out = append(out, fmt.Sprintf("declining %d high-severity finding(s) approved on the terminal at %s: %s", len(p.declines), when, strings.Join(ids, ", ")))
	}
	return out
}

// printable escapes control characters other than newline and tab, so a
// path or a reason can't hide lines of what is being approved.
func printable(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c != '\n' && c != '\t' && (c < 0x20 || c == 0x7f || (c >= 0x80 && c < 0xa0)) {
			fmt.Fprintf(&b, "\\x%02x", c)
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}
