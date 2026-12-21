package state

// Trusted keeps the approvals reeve may count on branch: terminal and
// session ones as always, and a signed one only while main is known to be
// the remote's (mainSynced), its envelope verifies with a key main lists
// now, and its statement names branch and the approval's key.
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
				a.signer, a.kind, a.summary = signer, it.Kind, it.Summary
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

// ItemRun is the kind a statement names for a changed file a check runs:
// its Item.Kind is ItemAsk, but its approver must have been shown the
// change (Item.Run), not only its words.
const ItemRun = "run"

// SignedKind is the kind a statement names for it.
func SignedKind(it Item) string {
	if it.Run != nil {
		return ItemRun
	}
	return it.Kind
}
