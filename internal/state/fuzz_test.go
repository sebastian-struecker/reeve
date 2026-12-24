package state

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

// Whatever an agent writes as a statement and signature, only an approver's
// key opens it, and only for reeve's own context.
func FuzzOnlyAnApproverSigns(f *testing.F) {
	good := Sign(approverKey, []byte(statementJSON), "")
	sig, _ := base64.StdEncoding.DecodeString(good.Sig)
	f.Add([]byte(statementJSON), sig, uint16(0), byte(0))
	f.Add([]byte(statementJSON), sig, uint16(20), byte(1))
	f.Add([]byte(`{}`), make([]byte, 64), uint16(0), byte(0))
	f.Fuzz(func(t *testing.T, statement, sig []byte, at uint16, flip byte) {
		if string(statement) != statementJSON {
			env := Envelope{Statement: string(statement), Sig: base64Of(sig), Signer: "homeserver"}
			if _, _, err := OpenSigned(env, approvers); err == nil {
				t.Errorf("opened %q, which no approver signed", statement)
			}
		}
		if _, _, err := OpenSigned(Sign(agentKey, statement, "homeserver"), approvers); err == nil {
			t.Errorf("opened %q, signed with the agent's key", statement)
		}
		bare := Envelope{Statement: string(statement), Sig: base64Of(ed25519.Sign(approverKey, statement))}
		if _, _, err := OpenSigned(bare, approvers); err == nil {
			t.Errorf("opened %q, signed without reeve's context", statement)
		}
		changed := []byte(statementJSON)
		changed[int(at)%len(changed)] ^= flip
		if _, _, err := OpenSigned(Envelope{Statement: string(changed), Sig: good.Sig}, approvers); (err == nil) != (flip == 0) {
			t.Errorf("a statement changed to %q: %v", changed, err)
		}
	})
}

// A statement Verify takes is unexpired and complete, and says what any
// other JSON reader finds in it.
func FuzzVerifiedStatement(f *testing.F) {
	f.Add([]byte(statementJSON), int64(0))
	f.Add([]byte(statementJSON), int64(24*60*60))
	f.Add([]byte(`{"v":1,"branch":"a","Branch":"b","items":[{"key":"k","kind":"test","summary":"s"}],"expires":"2026-12-21T21:30:00Z"}`), int64(0))
	f.Add([]byte(`{"v":1,"branch":"a","items":[null],"expires":"2026-12-21T21:30:00Z"}`), int64(0))
	f.Fuzz(func(t *testing.T, statement []byte, late int64) {
		now := signedAt.Add(time.Duration(late) * time.Second)
		st, _, err := Verify(Sign(approverKey, statement, ""), approvers, now)
		if err != nil {
			return
		}
		if exp, err := time.Parse(time.RFC3339, st.Expires); err != nil || !now.Before(exp) {
			t.Errorf("took %q at %s", statement, now)
		}
		var other map[string]any
		if err := json.Unmarshal(statement, &other); err != nil || other["branch"] != st.Branch || other["expires"] != st.Expires {
			t.Errorf("%q reads as %+v here and %v elsewhere", statement, st, other)
		}
		if st.V != StatementVersion || st.Branch == "" || len(st.Items) == 0 {
			t.Errorf("took %q", statement)
		}
		for _, it := range st.Items {
			if it.Key == "" || it.Kind == "" || it.Summary == "" {
				t.Errorf("took an incomplete item: %q", statement)
			}
		}
	})
}

// itemFrom is an item as reeve makes one, for file with content.
func itemFrom(kind byte, file, content string) Item {
	switch kind % 3 {
	case 0:
		return TestItem(file, []byte(content))
	case 1:
		return Item{Kind: ItemSecret, Key: ApprovalKey(ItemSecret, file, content), Signable: true, Summary: "possible secret in " + file}
	}
	return Item{Kind: ItemAsk, Key: ApprovalKey(ItemAsk, file, content), Shown: content, Terminal: true, Summary: file}
}

// A signed approval holds only on its branch, for the item signed with the
// words signed, while the key is on main and main is the remote's.
func FuzzSignedApprovalHolds(f *testing.F) {
	const all = byte(0)
	f.Add("fix/a", "fix/a", byte(0), byte(0), "a_test.go", "a_test.go", "x", "x", all)
	f.Add("fix/a", "fix/b", byte(0), byte(0), "a_test.go", "a_test.go", "x", "x", all)
	f.Add("fix/a", "fix/a", byte(0), byte(1), "a_test.go", "a_test.go", "x", "x", all)
	f.Add("fix/a", "fix/a", byte(0), byte(0), "a_test.go", "b_test.go", "x", "y", all)
	f.Add("fix/a", "fix/a", byte(2), byte(2), "a", "a", "x", "x", all)
	for bit := range 4 {
		f.Add("fix/a", "fix/a", byte(0), byte(0), "a_test.go", "a_test.go", "x", "x", byte(1)<<bit)
	}
	f.Fuzz(func(t *testing.T, signedBranch, branch string, signedKind, kind byte, signedFile, file, signedContent, content string, spoil byte) {
		signed, now := itemFrom(signedKind, signedFile, signedContent), itemFrom(kind, file, content)
		key, keys, synced, reworded := []byte(approverKey), approvers, spoil&1 == 0, spoil&8 != 0
		if spoil&2 != 0 {
			key = agentKey
		}
		if spoil&4 != 0 {
			keys = nil
		}
		if reworded {
			signed.Summary += "!"
		}
		approved := signedFor(t, key, signedBranch, signed)
		same := signedBranch == branch && signedKind%3 == kind%3 && signedFile == file && signedContent == content
		held := Approved(Trusted(approved, branch, keys, synced), now)
		if held && (!same || spoil&15 != 0 || !now.Signable) {
			t.Errorf("%+v signed on %q holds for %+v on %q (spoil %b)", signed, signedBranch, now, branch, spoil&15)
		}
		if Approved(approved, now) {
			t.Errorf("held without Trusted: %+v", now)
		}
	})
}

// What reeve pending shows of an item, signed and kept, holds for that item
// and for no other content of the file.
func FuzzSignedRoundTrip(f *testing.F) {
	f.Add("fix/a", "a_test.go", "x", "y")
	f.Add("fix/a", "\u202ea_test.go\n", "x", "y")
	f.Add("fix/a", "caf\xe9_test.go", "x", "y")
	f.Fuzz(func(t *testing.T, branch, file, content, other string) {
		it := TestItem(file, []byte(content))
		view, err := json.Marshal(PendingView{Branch: branch, Items: []Item{it, itemFrom(2, file, content)}})
		if err != nil {
			t.Fatal(err)
		}
		statement, err := StatementToSign(view, signedAt, time.Hour)
		if branch == "" {
			if err == nil {
				t.Errorf("signed without a branch: %s", statement)
			}
			return
		}
		if err != nil {
			t.Fatalf("%q isn't signed: %v", file, err)
		}
		env := Sign(approverKey, statement, "")
		st, _, err := Verify(env, approvers, signedAt)
		if err != nil || len(st.Items) != 1 {
			t.Fatalf("Verify = %+v, %v", st, err)
		}
		trusted := Trusted(WithSigned(nil, st, env, []Item{it}, "now"), st.Branch, approvers, true)
		if !Approved(trusted, it) {
			t.Errorf("the approval of %+v doesn't hold", it)
		}
		if changed := TestItem(file, []byte(other)); other != content && Approved(trusted, changed) {
			t.Errorf("the approval of %q holds for %q", content, other)
		}
	})
}

// A public key that reads is written back as the same key.
func FuzzParsePublicKey(f *testing.F) {
	for _, s := range []string{"", PublicKeyText(approvers[0].Key), sshLine(approvers[0].Key), "ssh-ed25519 AAAA", "ssh-ed25519 /////w=="} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		k, err := ParsePublicKey(s)
		if err != nil {
			return
		}
		if again, err := ParsePublicKey(PublicKeyText(k)); err != nil || !again.Equal(k) {
			t.Errorf("%q reads as %x, then %x, %v", s, k, again, err)
		}
	})
}
