package state

import (
	"fmt"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/runx"
)

// SessionAsk is what an agent may ask the human to approve in its own
// session, with approvals: session: the one command it runs, which the hook
// lets its tool put to the human. The command carries the summary, as some
// tools show the human only the command.
type SessionAsk struct {
	ID      string // a short hash of exactly what is approved
	Summary string // what the human reads, on one line
	Command string // the command the agent runs, exactly
}

// TicketTTL is how long the human has to answer the prompt.
const TicketTTL = time.Hour

// DecideSessionAsk is the ask for what waits on branch at tip, or why there
// is none.
func DecideSessionAsk(branch, tip string, p Pending, approved []Approval) (SessionAsk, string) {
	waiting := Unapproved(p.Items, approved)
	if len(waiting) == 0 {
		return SessionAsk{}, fmt.Sprintf("nothing on %s waits for approval", branch)
	}
	if p.Head != tip {
		return SessionAsk{}, fmt.Sprintf("the last reeve done on %s checked another commit than the branch holds now; run reeve done again first", branch)
	}
	var keys, shown, terminal []string
	for _, it := range waiting {
		if it.Terminal {
			terminal = append(terminal, it.Part)
		}
		keys = append(keys, it.Key)
		shown = append(shown, oneLine(itemSummary(it)))
	}
	if len(terminal) > 0 {
		return SessionAsk{}, fmt.Sprintf("%s only the human approves, in their terminal: `reeve approve %s`", strings.Join(terminal, ", "), branch)
	}
	id := ApprovalKey(append([]string{"session", branch}, keys...)...)[:12]
	summary := "approve on " + branch + ": " + strings.Join(shown, "; ")
	cmd := "reeve approve --in-session --id " + id + " --what " + runx.ShellQuote(summary) + " " + runx.ShellQuote(branch)
	return SessionAsk{ID: id, Summary: summary, Command: cmd}, ""
}

func itemSummary(it Item) string {
	switch it.Kind {
	case ItemTest:
		return "deleting test file " + it.Shown
	case ItemSecret:
		return "possible secret " + it.Shown + " (a false positive)"
	}
	return it.Shown
}

// oneLine escapes control characters, newlines too, so a path or a reason
// can't hide part of the summary.
func oneLine(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c < 0x20 || c == 0x7f || (c >= 0x80 && c < 0xa0) {
			fmt.Fprintf(&b, "\\x%02x", c)
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

// SessionTicket is the hook's note that the agent's tool is putting the
// session ask with ID to the human; reeve approve --in-session takes it.
type SessionTicket struct {
	ID    string    `json:"id"`
	Until time.Time `json:"until"`
}

func (w *WorkDir) SessionTicket(branch string) string {
	return w.branchFile("session-ticket", branch, ".json")
}

func (w *WorkDir) SaveSessionTicket(branch string, t SessionTicket) error {
	return WriteJSON(w.SessionTicket(branch), t)
}

// TakeSessionTicket removes the ticket and reports whether it was for id
// and still valid at now. Once taken it is gone, so one prompt approves once.
func (w *WorkDir) TakeSessionTicket(branch, id string, now time.Time) (bool, error) {
	var t SessionTicket
	found, err := ReadJSON(w.SessionTicket(branch), &t)
	if err != nil || !found {
		return false, err
	}
	if err := fsx.Remove(w.SessionTicket(branch)); err != nil {
		return false, err
	}
	return t.ID == id && now.Before(t.Until), nil
}
