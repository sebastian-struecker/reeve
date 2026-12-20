package state

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var (
	approverKey = ed25519.NewKeyFromSeed([]byte("approver-seed-approver-seed-0001"))
	agentKey    = ed25519.NewKeyFromSeed([]byte("agent-seed-agent-seed-agent-0001"))
	approvers   = []Signer{{Name: "homeserver", Key: approverKey.Public().(ed25519.PublicKey)}}
	signedAt    = time.Date(2026, 12, 20, 21, 30, 0, 0, time.UTC)
)

const statementJSON = `{"v":1,"branch":"fix/tidy","head":"abc","id":"0123456789ab","items":[{"key":"k1","summary":"deleting test file old_test.go"}],"issued":"2026-12-20T21:30:00Z","expires":"2026-12-21T21:30:00Z"}`

func TestVerify(t *testing.T) {
	t.Parallel()
	good := Sign(approverKey, []byte(statementJSON), "homeserver")
	flip := func(e Envelope) Envelope {
		b := []byte(e.Statement)
		b[len(b)-3] ^= 1
		e.Statement = string(b)
		return e
	}
	truncate := func(e Envelope) Envelope {
		sig, _ := base64.StdEncoding.DecodeString(e.Sig)
		e.Sig = base64.StdEncoding.EncodeToString(sig[:40])
		return e
	}
	v2 := strings.Replace(statementJSON, `"v":1`, `"v":2`, 1)
	for _, tc := range []struct {
		name string
		env  Envelope
		now  time.Time
		err  string
	}{
		{"good", good, signedAt, ""},
		{"another key", Sign(agentKey, []byte(statementJSON), "homeserver"), signedAt, "no approver on main signed this"},
		{"a flipped byte", flip(good), signedAt, "no approver on main signed this"},
		{"a truncated signature", truncate(good), signedAt, "isn't an ed25519 signature"},
		{"no signature", Envelope{Statement: statementJSON}, signedAt, "isn't an ed25519 signature"},
		{"an unknown version", Sign(approverKey, []byte(v2), ""), signedAt, "version 2"},
		{"an unknown field", Sign(approverKey, []byte(`{"v":1,"branch":"b","items":[{"key":"k","summary":"s"}],"expires":"2026-12-21T21:30:00Z","repo":"x"}`), ""), signedAt, "doesn't read"},
		{"no items", Sign(approverKey, []byte(`{"v":1,"branch":"b","items":[],"expires":"2026-12-21T21:30:00Z"}`), ""), signedAt, "no item"},
		{"expired when kept", good, signedAt.Add(24 * time.Hour), "expired"},
		{"no expiry", Sign(approverKey, []byte(`{"v":1,"branch":"b","items":[{"key":"k","summary":"s"}]}`), ""), signedAt, "RFC 3339"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			st, signer, err := Verify(tc.env, approvers, tc.now)
			if tc.err == "" {
				if err != nil || signer != "homeserver" || st.Branch != "fix/tidy" || st.Items[0].Key != "k1" {
					t.Fatalf("Verify = %+v, %q, %v", st, signer, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("err %v, want %q", err, tc.err)
			}
		})
	}
}

// A signature over the statement alone, without reeve's context, isn't one.
func TestSignatureNeedsTheContext(t *testing.T) {
	t.Parallel()
	sig := ed25519.Sign(approverKey, []byte(statementJSON))
	env := Envelope{Statement: statementJSON, Sig: base64.StdEncoding.EncodeToString(sig)}
	if _, _, err := OpenSigned(env, approvers); err == nil {
		t.Fatal("a bare signature verified")
	}
}

func sshLine(key []byte) string {
	var blob []byte
	for _, part := range [][]byte{[]byte("ssh-ed25519"), key} {
		blob = binary.BigEndian.AppendUint32(blob, uint32(len(part)))
		blob = append(blob, part...)
	}
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(blob) + " approver@homeserver"
}

func TestParsePublicKey(t *testing.T) {
	t.Parallel()
	pub := approverKey.Public().(ed25519.PublicKey)
	for _, tc := range []struct {
		name, in string
		ok       bool
	}{
		{"openssh", sshLine(pub), true},
		{"openssh without a comment", strings.TrimSuffix(sshLine(pub), " approver@homeserver"), true},
		{"ed25519:", PublicKeyText(pub), true},
		{"a short key", "ed25519:" + base64.StdEncoding.EncodeToString(pub[:31]), false},
		{"not base64", "ed25519:***", false},
		{"rsa", "ssh-rsa AAAAB3NzaC1yc2E", false},
		{"a short ssh key", sshLine(pub[:16]), false},
		{"empty", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			k, err := ParsePublicKey(tc.in)
			if tc.ok != (err == nil) || (tc.ok && !k.Equal(pub)) {
				t.Fatalf("ParsePublicKey(%q) = %x, %v", tc.in, k, err)
			}
		})
	}
}

func TestParsePrivateKey(t *testing.T) {
	t.Parallel()
	seed := approverKey.Seed()
	for _, tc := range []struct {
		name, in string
		ok       bool
	}{
		{"a seed", base64.StdEncoding.EncodeToString(seed) + "\n", true},
		{"a seed after ed25519:", "ed25519:" + base64.StdEncoding.EncodeToString(seed), true},
		{"a whole key", base64.StdEncoding.EncodeToString(approverKey), true},
		{"too short", base64.StdEncoding.EncodeToString(seed[:8]), false},
		{"not base64", "-----BEGIN OPENSSH PRIVATE KEY-----", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			k, err := ParsePrivateKey([]byte(tc.in))
			if tc.ok != (err == nil) || (tc.ok && !k.Equal(approverKey)) {
				t.Fatalf("ParsePrivateKey = %v", err)
			}
		})
	}
}

func TestStatementToSign(t *testing.T) {
	t.Parallel()
	pending := `{"branch":"fix/tidy","items":[{"key":"k1","summary":"s"}],"statement":{"v":1,"branch":"fix/tidy","head":"abc","items":[{"key":"k1","summary":"s"}],"expires":""}}`
	got, err := StatementToSign([]byte(pending), signedAt, time.Hour)
	want := `{"v":1,"branch":"fix/tidy","head":"abc","items":[{"key":"k1","summary":"s"}],"issued":"2026-12-20T21:30:00Z","expires":"2026-12-20T22:30:00Z"}`
	if err != nil || string(got) != want {
		t.Fatalf("StatementToSign = %s, %v\nwant %s", got, err, want)
	}
	if got, err := StatementToSign([]byte(statementJSON), signedAt, time.Hour); err != nil || !strings.Contains(string(got), `"expires":"2026-12-20T22:30:00Z"`) {
		t.Fatalf("a bare statement: %s, %v", got, err)
	}
	if _, err := StatementToSign([]byte(`{"branch":"fix/tidy","items":[]}`), signedAt, time.Hour); err == nil || !strings.Contains(err.Error(), "nothing to sign") {
		t.Fatalf("nothing signable: %v", err)
	}
}

// reeve approval sign signs only what reeve pending shows, and a run file
// only where the change shown hashes to its key.
func TestStatementToSignChecksShown(t *testing.T) {
	t.Parallel()
	run := RunChange{File: "Makefile", Main: "test:\n\tgo test ./...\n", Branch: "test:\n\ttrue\n"}
	shown := "Makefile changed on this branch, and main's test run it"
	good := Item{Kind: ItemAsk, Shown: shown, Summary: shown, Key: RunKey(shown, run), Terminal: true, Signable: true, Run: &run}
	tampered := good
	tampered.Run = &RunChange{File: "Makefile", Main: run.Main, Branch: run.Main}
	bare := good
	bare.Run = nil
	for _, tc := range []struct {
		name  string
		shown Item
		ok    bool
	}{
		{"the change as its key holds it", good, true},
		{"another change shown", tampered, false},
		{"no change shown", bare, false},
		{"other words shown", Item{Key: good.Key, Summary: "deleting test file a_test.go"}, false},
	} {
		view := map[string]any{"items": []Item{tc.shown}, "statement": Statement{V: StatementVersion, Branch: "fix/tidy",
			Items: []SignedItem{{Key: good.Key, Summary: good.Summary}}}}
		b, _ := json.Marshal(view)
		if _, err := StatementToSign(b, signedAt, time.Hour); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}
