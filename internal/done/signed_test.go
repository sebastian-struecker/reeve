package done

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/secrets"
	"github.com/sebastian-struecker/reeve/internal/state"
)

var testApprover = ed25519.NewKeyFromSeed([]byte("approver-seed-approver-seed-0001"))

func testSigners() []state.Signer {
	return []state.Signer{{Name: "homeserver", Key: testApprover.Public().(ed25519.PublicKey)}}
}

// signedApprovals are what reeve approve --signed keeps for items on branch.
func signedApprovals(t *testing.T, branch string, items []state.Item) []state.Approval {
	t.Helper()
	st := state.Statement{V: state.StatementVersion, Branch: branch, Expires: "2026-12-21T21:30:00Z"}
	for _, it := range items {
		st.Items = append(st.Items, state.SignedItem{Key: it.Key, Kind: state.SignedKind(it), Summary: it.Summary})
	}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	return state.WithSigned(nil, st, state.Sign(testApprover, b, ""), items, "2026-12-20 21:30")
}

// The words a signature holds for leave the line number out, as the key does.
func TestSecretSummary(t *testing.T) {
	t.Parallel()
	h := secrets.Hit{File: "k.go", Line: 3, Pattern: "AWS access key", Sum: "s"}
	moved := h
	moved.Line = 30
	items := secretItems([]secrets.Hit{h, moved})
	if items[0].Summary != "possible secret (AWS access key) in k.go" || items[0].Summary != items[1].Summary || !items[0].Signable {
		t.Fatalf("items %+v", items)
	}
}

// Which items a signature may approve: never a change to how or by whom
// approvals are made.
func TestSignableItems(t *testing.T) {
	t.Parallel()
	off, _ := approvalsAsk(config.ApprovalsAsk, config.ApprovalsOff)
	keys, _ := approversAsk(nil, []config.Approver{{Name: "agent", Key: "ed25519:x"}})
	reviewers, _ := reviewersAsk([]config.Reviewer{{ID: "opus", Run: "claude -p"}}, nil)
	tests, _ := testsAsk([]string{"**/*_test.go"}, nil)
	commands := weakenedAsks(config.Commands{Test: config.Lines{{Run: "make test"}}}, config.Commands{Test: config.Lines{{Run: "true"}}}, func(string) bool { return false })
	runFile := lineAsks([]check{{"", "make test", "test (make test)"}}, reader(map[string]string{"Makefile": "a"}), reader(map[string]string{"Makefile": "b"}))
	for _, tc := range []struct {
		name     string
		a        ask
		signable bool
	}{
		{"a dropped command line", commands[0], true},
		{"a dropped tests glob", tests, true},
		{"a dropped reviewer", reviewers, true},
		{"approvals: off", off, false},
		{"a new approver", keys, false},
		{"a changed Makefile", runFile[0], true},
	} {
		it := askItems([]ask{tc.a})[0]
		if it.Signable != tc.signable || it.Summary == "" {
			t.Errorf("%s: %+v", tc.name, it)
		}
	}
}

func TestApproversAsk(t *testing.T) {
	t.Parallel()
	a := config.Approver{Name: "homeserver", Key: "ed25519:AAAA"}
	b := config.Approver{Name: "laptop", Key: "ed25519:BBBB"}
	rekeyed := config.Approver{Name: "homeserver", Key: "ed25519:CCCC"}
	for _, tc := range []struct {
		name         string
		main, branch []config.Approver
		detail       string
	}{
		{"none", nil, nil, ""},
		{"the same, in another order", []config.Approver{a, b}, []config.Approver{b, a}, ""},
		{"one added", []config.Approver{a}, []config.Approver{a, b},
			"approvers: `laptop` added with key ed25519:BBBB on this branch (it applies once merged)"},
		{"the first added", nil, []config.Approver{a},
			"approvers: `homeserver` added with key ed25519:AAAA on this branch (it applies once merged)"},
		{"one removed", []config.Approver{a, b}, []config.Approver{b},
			"approvers: `homeserver` removed on this branch (it applies once merged)"},
		{"a key changed", []config.Approver{a}, []config.Approver{rekeyed},
			"approvers: `homeserver` now has key ed25519:CCCC on this branch (it applies once merged)"},
	} {
		got, ok := approversAsk(tc.main, tc.branch)
		if got.Detail != tc.detail || ok != (tc.detail != "") || (ok && (!got.Terminal || got.Signable)) {
			t.Errorf("%s: got %+v, %v", tc.name, got, ok)
		}
	}
}

// The report names the approver whose key verified the signature.
func TestApprovedRecordsSigned(t *testing.T) {
	t.Parallel()
	items := allItems(nil, []string{"a_test.go"}, nil)
	approved := state.Trusted(signedApprovals(t, "fix/tidy", items), "fix/tidy", testSigners(), true)
	want := []string{"a_test.go: approved by homeserver at 2026-12-20 21:30"}
	if got := approvedRecords(items, approved); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	unchecked := signedApprovals(t, "fix/tidy", items)
	if got := approvedRecords(items, unchecked); len(got) != 0 {
		t.Errorf("an unchecked signature was reported: %q", got)
	}
}

func TestDecidePendingView(t *testing.T) {
	t.Parallel()
	items := allItems(nil, []string{"a_test.go"}, nil)
	makefile := askItems(lineAsks([]check{{"", "make", "test (make)"}}, reader(map[string]string{"Makefile": "a"}), reader(map[string]string{"Makefile": "b"})))
	v := decidePendingView("fix/tidy", "abc", state.Pending{Head: "abc", Items: append(items, makefile...)})
	if !v.Current || v.ID != state.WaitID("fix/tidy", v.Items) || len(v.Items) != 2 || v.Items[1].Run == nil {
		t.Fatalf("view %+v", v)
	}
	off, _ := approvalsAsk(config.ApprovalsAsk, config.ApprovalsOff)
	text := pendingText(decidePendingView("fix/tidy", "abc", state.Pending{Head: "abc", Items: append(items, askItems([]ask{off})...)}), "abc")
	if !strings.Contains(text, "What waits on fix/tidy at abc (id ") || !strings.Contains(text, "No signature approves turning approvals off;") {
		t.Errorf("text %q", text)
	}
	big := askItems(lineAsks([]check{{"", "make", "test (make)"}}, reader(map[string]string{"Makefile": "a"}), reader(map[string]string{"Makefile": strings.Repeat("x", maxRunPart+1)})))
	if text := pendingText(decidePendingView("fix/tidy", "abc", state.Pending{Head: "abc", Items: big}), "abc"); !strings.Contains(text, "No signature approves the change to Makefile (the branch's Makefile is over 64 KiB);") {
		t.Errorf("over the cap: %q", text)
	}
	none := decidePendingView("fix/tidy", "def", state.Pending{Head: "abc"})
	if b, _ := json.Marshal(none); string(b) != `{"branch":"fix/tidy","current":true,"items":[]}` {
		t.Errorf("nothing waits: %s", b)
	}
	stale := decidePendingView("fix/tidy", "def", state.Pending{Head: "abc", Items: items})
	if stale.Current || !strings.Contains(pendingText(stale, "def"), "The branch is at def now") {
		t.Errorf("stale: %+v", stale)
	}
}

func TestSignedItems(t *testing.T) {
	t.Parallel()
	test := allItems(nil, []string{"a_test.go"}, nil)[0]
	off, _ := approvalsAsk(config.ApprovalsAsk, config.ApprovalsOff)
	terminal := askItems([]ask{off})[0]
	st := state.Statement{Items: []state.SignedItem{{Key: test.Key, Summary: test.Summary}, {Key: terminal.Key, Summary: terminal.Shown}, {Key: "later", Summary: "deleting test file b_test.go"}}}
	keep, refused := signedItems(st, []state.Item{test, terminal})
	if len(keep) != 2 || keep[0].Key != test.Key || keep[1].Key != "later" || len(refused) != 1 || refused[0].Key != terminal.Key {
		t.Fatalf("keep %+v, refused %+v", keep, refused)
	}
}

func TestApproverNote(t *testing.T) {
	t.Parallel()
	items := allItems(nil, []string{"a_test.go"}, nil)
	if got := approverNote(true, items, "fix/tidy"); !strings.Contains(got, "`reeve pending --json fix/tidy`") {
		t.Errorf("with approvers: %q", got)
	}
	off, _ := approvalsAsk(config.ApprovalsAsk, config.ApprovalsOff)
	if approverNote(false, items, "fix/tidy") != "" || approverNote(true, askItems([]ask{off}), "fix/tidy") != "" {
		t.Error("a note without approvers, or for what no signature approves")
	}
}

// A changed file a check runs: signable while each side fits the cap, and
// still only the terminal's in the session.
func TestRunFileSignable(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("x", maxRunPart+1)
	for _, tc := range []struct {
		name, main, branch, why string
	}{
		{"a small change", "a", "b", ""},
		{"main's over the cap", big, "b", "main's Makefile is over 64 KiB"},
		{"the branch's over the cap", "a", big, "the branch's Makefile is over 64 KiB"},
		{"not UTF-8", "a", "\xff", "the branch's Makefile isn't text"},
		{"holding NUL", "a\x00b", "b", "main's Makefile isn't text"},
	} {
		a, ok := runFileAsk("Makefile", reader(map[string]string{"Makefile": tc.main}), reader(map[string]string{"Makefile": tc.branch}), []string{"test"})
		if !ok || !a.Terminal || a.Signable != (tc.why == "") || a.Unsignable != tc.why || (a.Run != nil) != a.Signable {
			t.Errorf("%s: %+v", tc.name, a)
		}
	}
}

// An approver recomputes a run file's key from exactly what reeve pending
// --json carries: sha256 of "ask", shown, run.main and run.branch, NUL-joined.
func TestRunKeyFromPendingJSON(t *testing.T) {
	t.Parallel()
	added := askItems(lineAsks([]check{{"", "./scripts/t.sh", "test (./scripts/t.sh)"}}, reader(nil), reader(map[string]string{"scripts/t.sh": "#!/bin/sh\n<&>\n"})))
	pkg := askItems(lineAsks([]check{{"web", "npm test", "test (npm test)"}},
		reader(map[string]string{"web/package.json": `{"scripts":{"test":"jest"}}`}), reader(map[string]string{"web/package.json": `{"scripts":{"test":"true"}}`})))
	b, err := json.Marshal(decidePendingView("fix/tidy", "abc", state.Pending{Head: "abc", Items: append(added, pkg...)}))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Items []struct {
			Key, Shown string
			Run        struct{ File, Main, Branch string }
		}
	}
	if err := json.Unmarshal(b, &v); err != nil || len(v.Items) != 2 {
		t.Fatalf("%s: %v", b, err)
	}
	for _, it := range v.Items {
		h := sha256.Sum256([]byte("ask\x00" + it.Shown + "\x00" + it.Run.Main + "\x00" + it.Run.Branch))
		if hex.EncodeToString(h[:]) != it.Key {
			t.Errorf("%s: the key isn't recomputable from %s", it.Run.File, b)
		}
	}
	if v.Items[1].Run.Main != `{"test":"jest"}` {
		t.Errorf("package.json: main's part %q", v.Items[1].Run.Main)
	}
}
