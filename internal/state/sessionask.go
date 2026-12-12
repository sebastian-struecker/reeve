package state

import (
	"fmt"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/textx"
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

// Instruction tells the agent how to run Command so the hook asks the human.
func (a SessionAsk) Instruction() string {
	return "run exactly this command, alone, described as `" + a.Summary + "` or not at all; your tool asks the human to allow it"
}

// maxSessionCommand is the longest command the session asks with. The
// command, whose --what lists everything, is what the human reads: Claude
// Code (2.1.341) shows one of 4012 bytes in full but withholds one of 4186,
// still offering Yes. The limit is the command's alone: one of 2910 bytes
// with a description as long showed in full in an 80x24 terminal, scrolling,
// while the description and a hook's reason were cut.
const maxSessionCommand = 3000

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
		shown = append(shown, textx.PrintableLine(itemSummary(it)))
	}
	if len(terminal) > 0 {
		return SessionAsk{}, fmt.Sprintf("%s only the human approves, in their terminal: `reeve approve %s`", strings.Join(terminal, ", "), branch)
	}
	id := ApprovalKey(append([]string{"session", branch}, keys...)...)[:12]
	summary := "approve on " + textx.PrintableLine(branch) + ": " + strings.Join(shown, "; ")
	cmd := "reeve approve --in-session --id " + id + " --what " + runx.ShellQuote(summary) + " " + runx.ShellQuote(branch)
	if len(cmd) > maxSessionCommand {
		return SessionAsk{}, fmt.Sprintf("what waits on %s (%d %s) is too long to read in a prompt; the human approves it in their terminal: `reeve approve %s`",
			branch, len(waiting), textx.Plural(len(waiting), "item", "items"), branch)
	}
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

// SessionTicket is the hook's note that the agent's tool is asking the
// human whether Command may run, in Session. The hook keeps the approval
// when that same call has run (PostToolUse), so only a yes approves.
type SessionTicket struct {
	ID      string    `json:"id"`
	Session string    `json:"session"`
	Command string    `json:"command"`
	Until   time.Time `json:"until"`
}

// Matches: the call that ran is the one the human was asked about.
func (t SessionTicket) Matches(session, command string, now time.Time) bool {
	return t.ID != "" && t.Session == session && t.Command == strings.TrimSpace(command) && now.Before(t.Until)
}

func (w *WorkDir) SessionTicket(branch string) string {
	return w.branchFile("session-ticket", branch, ".json")
}

func (w *WorkDir) SaveSessionTicket(branch string, t SessionTicket) error {
	return WriteJSON(w.SessionTicket(branch), t)
}

// LoadSessionTicket is the zero ticket when there is none.
func (w *WorkDir) LoadSessionTicket(branch string) (SessionTicket, error) {
	var t SessionTicket
	_, err := ReadJSON(w.SessionTicket(branch), &t)
	return t, err
}

// DropSessionTicket: once used, a ticket is gone, so one prompt approves once.
func (w *WorkDir) DropSessionTicket(branch string) error { return fsx.Remove(w.SessionTicket(branch)) }
