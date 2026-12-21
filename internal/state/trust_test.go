package state

import (
	"encoding/base64"
	"encoding/json"
	"slices"
	"testing"
)

// signedFor is a signed approval of items on branch, as reeve approve
// --signed keeps it.
func signedFor(t *testing.T, key []byte, branch string, items ...Item) []Approval {
	t.Helper()
	st := Statement{V: StatementVersion, Branch: branch, Expires: "2026-12-21T21:30:00Z"}
	for _, it := range items {
		st.Items = append(st.Items, SignedItem{Key: it.Key, Kind: SignedKind(it), Summary: it.Summary})
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	env := Sign(key, b, "")
	return WithSigned(nil, st, env, items, "2026-12-20 21:30")
}

func TestTrusted(t *testing.T) {
	t.Parallel()
	test := TestItem("old_test.go", []byte("package app"))
	secret := Item{Kind: ItemSecret, Part: "k.go", Shown: "k.go:3: AWS key", Key: "ks", Signable: true, Summary: "possible secret (AWS key) in k.go"}
	approvalsOff := Item{Kind: ItemAsk, Part: "turning approvals off", Shown: "approvals: ask on main, off on this branch", Key: "ka", Terminal: true}
	terminalOK := []Approval{{Key: test.Key, Shown: "old_test.go"}, {Key: "ka", Via: ViaSession}}
	run := RunChange{File: "Makefile", Main: "test:\n\tgo test ./...\n", Branch: "test:\n\ttrue\n"}
	makefile := Item{Kind: ItemAsk, Shown: "Makefile changed", Summary: "Makefile changed", Key: RunKey("Makefile changed", run), Terminal: true, Signable: true, Run: &run}
	rewritten := test
	rewritten.Summary = "deleting test file harmless_test.go"
	forged := signedFor(t, approverKey, "fix/tidy", test)
	forged[0].Signed.Sig = base64Of(make([]byte, 64))
	for _, tc := range []struct {
		name     string
		approved []Approval
		keys     []Signer
		synced   bool
		items    []Item
		open     []Item // what still waits
	}{
		{"terminal and session approvals hold as before", terminalOK, nil, false, []Item{test, approvalsOff}, nil},
		{"a signed one holds", signedFor(t, approverKey, "fix/tidy", test, secret), approvers, true, []Item{test, secret}, nil},
		{"one the agent made up doesn't", forged, approvers, true, []Item{test}, []Item{test}},
		{"one signed with the agent's key doesn't", signedFor(t, agentKey, "fix/tidy", test), approvers, true, []Item{test}, []Item{test}},
		{"one for another branch doesn't", signedFor(t, approverKey, "fix/other", test), approvers, true, []Item{test}, []Item{test}},
		{"one whose words differ from reeve's doesn't", signedFor(t, approverKey, "fix/tidy", rewritten), approvers, true, []Item{test}, []Item{test}},
		{"once main drops the key, it doesn't", signedFor(t, approverKey, "fix/tidy", test), nil, true, []Item{test}, []Item{test}},
		{"while main may not be the remote's, it doesn't", signedFor(t, approverKey, "fix/tidy", test), approvers, false, []Item{test}, []Item{test}},
		{"one signed as another kind doesn't", signedFor(t, approverKey, "fix/tidy", Item{Kind: ItemAsk, Key: makefile.Key, Signable: true, Summary: makefile.Summary}),
			approvers, true, []Item{makefile}, []Item{makefile}},
		{"one for a changed run file holds", signedFor(t, approverKey, "fix/tidy", makefile), approvers, true, []Item{makefile}, nil},
		{"nor for an item only the terminal approves", signedFor(t, approverKey, "fix/tidy", Item{Key: "ka", Signable: true, Summary: approvalsOff.Shown}),
			approvers, true, []Item{approvalsOff}, []Item{approvalsOff}},
		{"a Via that claims none but carries an envelope is signed", func() []Approval {
			a := signedFor(t, agentKey, "fix/tidy", test)
			a[0].Via = ""
			return a
		}(), approvers, true, []Item{test}, []Item{test}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := Unapproved(tc.items, Trusted(tc.approved, "fix/tidy", tc.keys, tc.synced))
			if !slices.EqualFunc(got, tc.open, func(a, b Item) bool { return a.Key == b.Key }) {
				t.Fatalf("still waiting %v, want %v", got, tc.open)
			}
		})
	}
}

// Without Trusted, a signed approval never holds: a raw read fails closed.
func TestSignedNeedsTrusted(t *testing.T) {
	t.Parallel()
	test := TestItem("old_test.go", []byte("package app"))
	if Approved(signedFor(t, approverKey, "fix/tidy", test), test) {
		t.Fatal("an unchecked signed approval held")
	}
}

func TestTrustedNamesTheApprover(t *testing.T) {
	t.Parallel()
	test := TestItem("old_test.go", []byte("package app"))
	got := Trusted(signedFor(t, approverKey, "fix/tidy", test), "fix/tidy", approvers, true)
	if a, ok := Holding(got, test); !ok || a.SignedBy() != "homeserver" {
		t.Fatalf("Holding = %+v, %v", a, ok)
	}
}

func base64Of(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
