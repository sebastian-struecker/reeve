package done

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/secrets"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// item is one thing only the human may approve: a change that weakens
// main's checks, a test file main has that the branch deletes, or a
// possible secret the branch adds. Key is a hash of exactly what is
// approved, so an approval holds while that stays the same, however the
// rest of the branch changes, and a new or changed item asks again.
type item struct {
	Kind  string `json:"kind"`  // kindAsk, kindTest or kindSecret
	Part  string `json:"part"`  // in "Needs you": "the change to Makefile"
	Shown string `json:"shown"` // what reeve approve shows
	Key   string `json:"key"`
}

const (
	kindAsk    = "ask"
	kindTest   = "test"
	kindSecret = "secret"
)

// approval is an item the human approved, and when.
type approval = state.Approval

func itemKey(parts ...string) string { return state.ApprovalKey(parts...) }

// pendingItems: the asks and test deletions only with approvals: ask; a
// possible secret always.
func pendingItems(asks []ask, testDeletes []string, onMain map[string][]byte, hits []secrets.Hit, asksOn bool) []item {
	var out []item
	if asksOn {
		for _, a := range asks {
			out = append(out, item{Kind: kindAsk, Part: a.Part, Shown: a.Detail, Key: itemKey(kindAsk, a.key())})
		}
		for _, f := range testDeletes {
			out = append(out, item{Kind: kindTest, Part: f, Shown: f, Key: state.TestDeleteKey(f, onMain[f])})
		}
	}
	for _, h := range hits {
		out = append(out, item{Kind: kindSecret, Part: h.File, Shown: h.String(), Key: secretKey(h)})
	}
	return out
}

// secretKey leaves the line number out: the same line, moved, is the same
// false positive.
func secretKey(h secrets.Hit) string { return itemKey(kindSecret, h.File, h.Pattern, h.Sum) }

// unapproved keeps the items no approval holds for.
func unapproved(items []item, approved []approval) []item {
	var out []item
	for _, it := range items {
		if !state.Approved(approved, it.Key) {
			out = append(out, it)
		}
	}
	return out
}

func (r *run) pendingItems() []item {
	return pendingItems(r.asks, r.testDeletes, r.testsOnMain, r.secretHits, r.settings.Approvals.Asks())
}

// waiting is what still needs the human before the push.
func (r *run) waiting() []item { return unapproved(r.pendingItems(), r.approved) }

func (r *run) needsApproval() bool { return len(r.waiting()) > 0 }

const approvalStep = "approval"

// parts names what is approved: "the change to Makefile and deleting 2 test files".
func parts(items []item) string {
	var asks []string
	var tests, secrets int
	for _, it := range items {
		switch it.Kind {
		case kindAsk:
			asks = append(asks, it.Part)
		case kindTest:
			tests++
		case kindSecret:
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
	deadline, waits := approvalDeadline(r.started, r.d.now(), r.o.ApprovalWait)
	fmt.Fprint(r.o.Stdout, needsYouText(s, r.held, parts(r.waiting()), approveHint(r.branch, deadline, waits)))
	from := r.d.now()
	if waits && r.pollApprovals(deadline) {
		r.record(Step{Name: approvalStep, Status: OK, Note: "approved by you while reeve done waited", Took: r.d.now().Sub(from)})
		return r.pushApproved()
	}
	if waits {
		fmt.Fprintf(r.o.Stdout, "No approval by %s. %s\n", deadline.Format("15:04"), approveHint(r.branch, deadline, false))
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

func printLines(w io.Writer, lines []string) {
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}

// view is what reeve approve shows before its question.
func view(items []item) string {
	var b strings.Builder
	for _, sec := range []struct{ kind, title string }{
		{kindAsk, "Changes to what the checks run:"},
		{kindTest, "Test files main has that this branch deletes or renames away:"},
		{kindSecret, "Possible secrets this branch adds (approve only false positives):"},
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
			fmt.Fprintf(&b, "  %s\n", printable(it.Shown))
		}
	}
	return b.String()
}

// approvedRecords are the report's lines for the items an approval holds for.
func approvedRecords(items []item, approved []approval) []string {
	when := map[string]string{}
	for _, a := range approved {
		when[a.Key] = a.When
	}
	var out []string
	for _, it := range items {
		if w, ok := when[it.Key]; ok {
			out = append(out, fmt.Sprintf("%s: approved with reeve approve at %s", printable(it.Shown), w))
		}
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
