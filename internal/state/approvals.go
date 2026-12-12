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
	// ViaSession for the agent's session.
	Via string `json:"via,omitempty"`
}

const ViaSession = "session"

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

// Approved reports whether an approval holds for key.
func Approved(approved []Approval, key string) bool {
	for _, a := range approved {
		if a.Key == key {
			return true
		}
	}
	return false
}
