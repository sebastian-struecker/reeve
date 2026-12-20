package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/sebastian-struecker/reeve/internal/textx"
)

// Trusted keeps the approvals reeve may count on branch. A terminal or
// session approval counts as it always has. A signed one counts only while
// main is known to be the remote's main (mainSynced: main lists the keys,
// and a main moved here could list the agent's), its envelope verifies with
// a key main lists now, so removing a key on main revokes what it signed,
// and its statement names branch and the approval's key. Approved then also
// needs the item to be signable, with the words that were signed.
func Trusted(approved []Approval, branch string, keys []Signer, mainSynced bool) []Approval {
	var out []Approval
	for _, a := range approved {
		if !a.signed() {
			out = append(out, a)
			continue
		}
		if !mainSynced || a.Signed == nil {
			continue
		}
		st, signer, err := OpenSigned(*a.Signed, keys)
		if err != nil || st.Branch != branch {
			continue
		}
		for _, it := range st.Items {
			if it.Key == a.Key {
				a.signer, a.summary = signer, it.Summary
				out = append(out, a)
				break
			}
		}
	}
	return out
}

// HasSigned: some approval claims a signature.
func HasSigned(approved []Approval) bool {
	for _, a := range approved {
		if a.signed() {
			return true
		}
	}
	return false
}

// WithSigned adds an approval for each item st signs that waits, with env
// kept so every read checks it again.
func WithSigned(approved []Approval, st Statement, env Envelope, waiting []Item, when string) []Approval {
	out := append([]Approval(nil), approved...)
	for _, it := range waiting {
		for _, s := range st.Items {
			if s.Key == it.Key {
				e := env
				out = append(out, Approval{Key: it.Key, Shown: it.Shown, When: when, Via: ViaSigned, Signed: &e})
				break
			}
		}
	}
	return out
}

// WaitID is a short hash of what waits on branch, by its items' keys: the
// session ask's --id, and the id reeve pending shows.
func WaitID(branch string, items []Item) string {
	parts := []string{"session", branch}
	for _, it := range items {
		parts = append(parts, it.Key)
	}
	return ApprovalKey(parts...)[:12]
}

// ToSign is the statement an approver signs for what waits in p: its
// signable items, without the times the signer adds.
func ToSign(branch string, p Pending) Statement {
	st := Statement{V: StatementVersion, Branch: branch, Head: p.Head, Items: []SignedItem{}}
	var signable []Item
	for _, it := range p.Items {
		if it.Signable && it.Summary != "" {
			signable = append(signable, it)
			st.Items = append(st.Items, SignedItem{Key: it.Key, Summary: it.Summary})
		}
	}
	if len(signable) > 0 {
		st.ID = WaitID(branch, signable)
	}
	return st
}

// StatementToSign reads what reeve pending --json printed, or a statement
// alone, and gives the bytes to sign: the statement with issued at now and
// expires ttl later.
func StatementToSign(input []byte, now time.Time, ttl time.Duration) ([]byte, error) {
	var view struct {
		Statement *Statement `json:"statement"`
		Items     []Item     `json:"items"`
	}
	if err := json.Unmarshal(input, &view); err != nil {
		return nil, fmt.Errorf("can't read the statement: %w", err)
	}
	st := view.Statement
	if err := checkShown(st, view.Items); err != nil {
		return nil, err
	}
	if st == nil {
		st = &Statement{}
		if err := json.Unmarshal(input, st); err != nil {
			return nil, fmt.Errorf("can't read the statement: %w", err)
		}
	}
	if st.V != StatementVersion || st.Branch == "" || len(st.Items) == 0 {
		return nil, errors.New("nothing to sign: no statement with a branch and items (reeve pending --json gives none when no item may be signed)")
	}
	st.Issued = now.UTC().Format(time.RFC3339)
	st.Expires = now.Add(ttl).UTC().Format(time.RFC3339)
	return json.Marshal(st)
}

// checkShown refuses to sign what reeve pending --json doesn't show as
// it is: the pending file is the agent's to write, so each signed item must
// be one shown, and a run file's shown change must hash to its key.
func checkShown(st *Statement, items []Item) error {
	if st == nil {
		return nil
	}
	for _, s := range st.Items {
		i := slices.IndexFunc(items, func(it Item) bool { return it.Key == s.Key })
		if i < 0 || items[i].Summary != s.Summary {
			return fmt.Errorf("not signed: the statement holds %q, which reeve pending doesn't show", s.Summary)
		}
		if it := items[i]; it.Terminal && (it.Run == nil || RunKey(it.Shown, *it.Run) != it.Key || it.Summary != textx.PrintableLine(it.Shown)) {
			return fmt.Errorf("not signed: what reeve pending shows for %s isn't what its key holds", textx.PrintableLine(it.Part))
		}
	}
	return nil
}
