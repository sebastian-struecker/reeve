package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/textx"
)

// PendingView is reeve pending --json, and what reeve approval sign reads:
// what waits on Branch as the last reeve done (or the test guard) left it
// at Head. Current: the branch is still at Head.
type PendingView struct {
	Branch  string `json:"branch"`
	Head    string `json:"head,omitempty"`
	Current bool   `json:"current"`
	ID      string `json:"id,omitempty"`
	Items   []Item `json:"items"`
}

// StatementToSign reads what reeve pending --json printed and gives the
// bytes an approver signs: its signable items, issued at now, expiring ttl
// later.
func StatementToSign(input []byte, now time.Time, ttl time.Duration) ([]byte, error) {
	var v PendingView
	if err := decodeStrict(input, &v); err != nil {
		return nil, fmt.Errorf("can't read what reeve pending --json printed: %w", err)
	}
	st := Statement{V: StatementVersion, Branch: v.Branch, Head: v.Head}
	for _, it := range v.Items {
		if !it.Signable {
			continue
		}
		if err := checkShown(it); err != nil {
			return nil, err
		}
		st.Items = append(st.Items, SignedItem{Key: it.Key, Kind: SignedKind(it), Summary: it.Summary})
	}
	if st.Branch == "" || len(st.Items) == 0 {
		return nil, errors.New("nothing to sign: no item on a branch that a signature may approve")
	}
	st.Issued = now.UTC().Format(time.RFC3339)
	st.Expires = now.Add(ttl).UTC().Format(time.RFC3339)
	return json.Marshal(st)
}

// checkShown refuses to sign an item reeve pending couldn't have shown:
// the pending file is the agent's to write, so a run file's change must be
// there, as text, and hash to its key.
func checkShown(it Item) error {
	switch {
	case it.Kind != ItemAsk && it.Kind != ItemTest && it.Kind != ItemSecret:
		return fmt.Errorf("not signed: %q isn't a kind of item reeve shows", it.Kind)
	case it.Key == "" || it.Summary == "":
		return errors.New("not signed: an item lacks its key or its words")
	case it.Run == nil:
		return nil
	}
	r := *it.Run
	if strings.Contains(it.Shown+r.Main+r.Branch, "\x00") || RunKey(it.Shown, r) != it.Key || it.Summary != textx.PrintableLine(it.Shown) {
		return fmt.Errorf("not signed: what reeve pending shows for %s isn't what its key holds", textx.PrintableLine(r.File))
	}
	return nil
}
