package state

import (
	"slices"

	"github.com/sebastian-struecker/reeve/internal/fsx"
)

// Item is one thing only the human may approve: a change that weakens
// main's checks, a test file main has that the branch deletes, or a
// possible secret the branch adds. Key is a hash of exactly what is
// approved, so an approval holds while that stays the same, however the
// rest of the branch changes, and a new or changed item asks again.
type Item struct {
	Kind  string `json:"kind"`  // ItemAsk, ItemTest or ItemSecret
	Part  string `json:"part"`  // in "Needs you": "the change to Makefile"
	Shown string `json:"shown"` // what reeve approve shows
	Key   string `json:"key"`
	// Terminal: the agent's session can't approve it, only reeve approve in
	// the human's terminal, or a signature where Signable.
	Terminal bool `json:"terminal,omitempty"`
	// Signable: an approver's signature may approve it (reeve approve
	// --signed), for the words in Summary. A change to who approves, or how,
	// never is.
	Signable bool   `json:"signable,omitempty"`
	Summary  string `json:"summary,omitempty"` // one stable line: no line numbers
	// Run: for a changed file a check runs, the parts its key holds, so an
	// approver can show the change and recompute the key from what it shows.
	Run *RunChange `json:"run,omitempty"`
	// Unsignable says why no signature approves an item that could be.
	Unsignable string `json:"unsignable,omitempty"`
}

// RunChange is a run file as main and the branch have it: Main and Branch
// are what the key holds of each ("" where that side has no such file).
type RunChange struct {
	File   string `json:"file"`
	Main   string `json:"main"`
	Branch string `json:"branch"`
}

// RunKey is the key of the item for run file r, shown as detail: what an
// approver recomputes from reeve pending --json before it signs.
func RunKey(detail string, r RunChange) string {
	return ApprovalKey(ItemAsk, detail, r.Main, r.Branch)
}

const (
	ItemAsk    = "ask"
	ItemTest   = "test"
	ItemSecret = "secret"
)

// Pending is what waits for the human on a branch, for reeve approve and
// the session ask: what the last reeve done left, and test files the hook
// blocked deleting. reeve done checks its own items against the approvals,
// never this file.
type Pending struct {
	Head  string `json:"head"`
	Items []Item `json:"items"`
}

func (w *WorkDir) LoadPending(branch string) (Pending, error) {
	var p Pending
	_, err := ReadJSON(w.Pending(branch), &p)
	return p, err
}

// SavePending keeps what waits for the human, or removes the file when
// nothing does.
func (w *WorkDir) SavePending(branch string, p Pending) error {
	if len(p.Items) == 0 {
		return fsx.Remove(w.Pending(branch))
	}
	return WriteJSON(w.Pending(branch), p)
}

// TestItem is deleting test file f; an approval holds for the file as main
// has it.
func TestItem(f string, onMain []byte) Item {
	return Item{Kind: ItemTest, Part: f, Shown: f, Key: TestDeleteKey(f, onMain), Signable: true, Summary: "deleting test file " + f}
}

// WithWaiting adds items to what waits at tip: p's items still wait when p
// was left at tip, and an item already there isn't added twice.
func WithWaiting(p Pending, tip string, items []Item) Pending {
	out := Pending{Head: tip}
	if p.Head == tip {
		out.Items = slices.Clone(p.Items)
	}
	for _, it := range items {
		if !slices.ContainsFunc(out.Items, func(o Item) bool { return o.Key == it.Key }) {
			out.Items = append(out.Items, it)
		}
	}
	return out
}

// Unapproved keeps the items no approval holds for.
func Unapproved(items []Item, approved []Approval) []Item {
	var out []Item
	for _, it := range items {
		if !Approved(approved, it) {
			out = append(out, it)
		}
	}
	return out
}
