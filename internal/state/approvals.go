package state

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Approval is one thing the human approved with reeve approve. Key is a hash
// of exactly what was approved: reeve done and the hooks compute the same
// key for the same thing, and an approval holds only while it matches.
type Approval struct {
	Key   string `json:"key"`
	Shown string `json:"shown"` // for a human reading the file
	When  string `json:"when"`
	// Via is how it was approved: "" for reeve approve in a terminal,
	// ViaSession for the agent's session, ViaSigned for an approver's
	// signature (reeve approve --signed).
	Via string `json:"via,omitempty"`
	// Signed is the approver's envelope, checked again on every read.
	Signed *Envelope `json:"signed,omitempty"`

	// Set only by Trusted, never read from the file: the approver on main
	// whose key verified Signed, and what the statement says of Key.
	signer, kind, summary string
}

const (
	ViaSession = "session"
	ViaSigned  = "signed"
)

// signed: the approval claims an approver's signature, so only Trusted's
// check lets it count.
func (a Approval) signed() bool { return a.Via == ViaSigned || a.Signed != nil }

// SignedBy is the approver whose key verified a signed approval, or "".
func (a Approval) SignedBy() string { return a.signer }

type approvalsFile struct {
	Approved []Approval `json:"approved"`
}

// ApprovalKey hashes the parts of what is approved.
func ApprovalKey(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:])
}

// TestDeleteKey is the key for deleting a test file main has: its path and
// its content on main, so main changing the file asks again.
func TestDeleteKey(path string, onMain []byte) string {
	return ApprovalKey("test", path, ApprovalKey(string(onMain)))
}

// Approvals holds what the human approved with reeve approve.
func (w *WorkDir) Approvals(branch string) string { return w.branchFile("approvals", branch, ".json") }

func (w *WorkDir) LoadApprovals(branch string) ([]Approval, error) {
	var f approvalsFile
	if _, err := ReadJSON(w.Approvals(branch), &f); err != nil {
		return nil, err
	}
	return f.Approved, nil
}

func (w *WorkDir) SaveApprovals(branch string, approved []Approval) error {
	return WriteJSON(w.Approvals(branch), approvalsFile{Approved: approved})
}

// WithApprovals adds the items to what was approved before.
func WithApprovals(approved []Approval, items []Item, when, via string) []Approval {
	out := append([]Approval(nil), approved...)
	for _, it := range items {
		out = append(out, Approval{Key: it.Key, Shown: it.Shown, When: when, Via: via})
	}
	return out
}

// Approved reports whether an approval holds for it.
func Approved(approved []Approval, it Item) bool {
	_, ok := Holding(approved, it)
	return ok
}

// Holding is the latest approval that holds for it.
func Holding(approved []Approval, it Item) (Approval, bool) {
	for i := len(approved) - 1; i >= 0; i-- {
		if approved[i].holds(it) {
			return approved[i], true
		}
	}
	return Approval{}, false
}

// holds: a terminal or session approval holds for its key, as it always
// has. A signed one also needs Trusted's check, an item a signature may
// approve, and its kind and words now to be the ones signed.
func (a Approval) holds(it Item) bool {
	if a.Key != it.Key {
		return false
	}
	if !a.signed() {
		return true
	}
	return a.signer != "" && it.Signable && it.Summary != "" && a.summary == it.Summary && a.kind == SignedKind(it)
}
