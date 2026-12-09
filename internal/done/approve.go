package done

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/secrets"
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
type approval struct {
	Key   string `json:"key"`
	Shown string `json:"shown"`
	When  string `json:"when"`
}

func itemKey(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:])
}

// pendingItems: the asks and test deletions only with approvals: ask; a
// possible secret always.
func pendingItems(asks []ask, testDeletes []string, testSums map[string]string, hits []secrets.Hit, asksOn bool) []item {
	var out []item
	if asksOn {
		for _, a := range asks {
			out = append(out, item{Kind: kindAsk, Part: a.Part, Shown: a.Detail, Key: itemKey(kindAsk, a.key())})
		}
		for _, f := range testDeletes {
			// The file as main has it: if main changes it, deleting it asks again.
			out = append(out, item{Kind: kindTest, Part: f, Shown: f, Key: itemKey(kindTest, f, testSums[f])})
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

func approvedKeys(approved []approval) map[string]bool {
	keys := map[string]bool{}
	for _, a := range approved {
		keys[a.Key] = true
	}
	return keys
}

// unapproved keeps the items no approval holds for.
func unapproved(items []item, approved []approval) []item {
	keys := approvedKeys(approved)
	var out []item
	for _, it := range items {
		if !keys[it.Key] {
			out = append(out, it)
		}
	}
	return out
}

func (r *run) pendingItems() []item {
	return pendingItems(r.asks, r.testDeletes, r.testSums, r.secretHits, r.settings.Approvals.Asks())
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
// approve: exit 3, and the command that approves it.
func (r *run) waitForYou() int {
	s := Step{Name: approvalStep, Status: Wait, Note: "needs you"}
	r.steps = append(r.steps, s)
	fmt.Fprint(r.o.Stdout, needsYouText(s, r.held, parts(r.waiting()), r.branch))
	return ExitNeedsYou
}

// needsYouText is the approval step's line, then the verdict held for it,
// then what the human has to approve and how.
func needsYouText(s Step, held []string, what, branch string) string {
	var b strings.Builder
	printStep(&b, s)
	printLines(&b, held)
	fmt.Fprintf(&b, "Needs you: %s to approve. %s\n", what, approveHint(branch))
	return b.String()
}

func approveHint(branch string) string {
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
