package hook

import (
	"crypto/ed25519"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
)

var (
	approverKey = ed25519.NewKeyFromSeed([]byte("approver-seed-approver-seed-0001"))
	agentKey    = ed25519.NewKeyFromSeed([]byte("agent-seed-agent-seed-agent-0001"))
)

// signedDelete is a signed approval of deleting main_test.go as main has it.
func signedDelete(t *testing.T, key ed25519.PrivateKey, branch string, it state.Item) []state.Approval {
	t.Helper()
	st := state.Statement{V: state.StatementVersion, Branch: branch, Expires: "2026-12-21T21:30:00Z",
		Items: []state.SignedItem{{Key: it.Key, Kind: state.SignedKind(it), Summary: it.Summary}}}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	return state.WithSigned(nil, st, state.Sign(key, b, ""), []state.Item{it}, "2026-12-20 21:30")
}

// A signed approval to delete a test file lets the delete through only with
// a key main lists: one the agent made up still blocks.
func TestOpenDeletesSigned(t *testing.T) {
	t.Parallel()
	files := []string{"main_test.go"}
	objs := []gitx.Object{{Type: "blob", Data: []byte("package main")}}
	it := state.TestItem("main_test.go", objs[0].Data)
	keys := []state.Signer{{Name: "homeserver", Key: approverKey.Public().(ed25519.PublicKey)}}
	forged := signedDelete(t, approverKey, "feature/x", it)
	forged[0].Signed.Statement = strings.Replace(forged[0].Signed.Statement, "feature/x", "feature/y", 1)
	for _, tc := range []struct {
		name     string
		approved []state.Approval
		open     bool
	}{
		{"signed by main's approver", signedDelete(t, approverKey, "feature/x", it), false},
		{"signed with the agent's own key", signedDelete(t, agentKey, "feature/x", it), true},
		{"edited after signing", forged, true},
		{"signed as another kind", func() []state.Approval {
			ask := it
			ask.Kind = state.ItemAsk
			return signedDelete(t, approverKey, "feature/x", ask)
		}(), true},
		{"for main's file as it was", signedDelete(t, approverKey, "feature/x", state.TestItem("main_test.go", []byte("old"))), true},
		{"an approval made with reeve approve", state.WithApprovals(nil, []state.Item{it}, "2026-12-20 21:30", ""), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := openDeletes(files, objs, state.Trusted(tc.approved, "feature/x", keys, true))
			if open := slices.Equal(got, files); open != tc.open {
				t.Fatalf("open %v, want %v", got, tc.open)
			}
		})
	}
}

// With approvers: on main, a blocked delete also waits for one of them.
func TestTestGuardForApprovers(t *testing.T) {
	t.Parallel()
	f := testFacts(t, goodConfig+"approvers:\n  - {name: homeserver, key: "+state.PublicKeyText(approverKey.Public().(ed25519.PublicKey))+"}\n")
	out := f.pre(bashPayload(t, root, "rm main_test.go"))
	if !strings.Contains(out.Deny, "reeve approve --test-delete main_test.go") || !strings.Contains(out.Deny, "it waits in `reeve pending feature/x`") {
		t.Fatalf("deny %q", out.Deny)
	}
	if !slices.Equal(f.waited, []string{"main_test.go"}) {
		t.Errorf("waited %v", f.waited)
	}
}
