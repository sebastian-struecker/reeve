package done

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/secrets"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

var (
	oneAsk       = []ask{{Part: "the change to Makefile", Detail: "Makefile changed on this branch, and main's test (make) run it"}}
	approvals    = config.VersionLine() + "reviewers: []\n"
	approvalsOff = config.VersionLine() + "approvals: off\nreviewers: []\n"
)

var oneHit = secrets.Hit{File: "a.json", Line: 3, Pattern: "aws-access-key", Sum: "s1"}

func TestNeedsApproval(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		config string
		set    func(*run)
		want   bool
		parts  string // what the approval names; "" skips the check
	}{
		{"nothing pending", approvals, func(*run) {}, false, ""},
		{"asks", approvals, func(r *run) { r.asks = oneAsk }, true, ""},
		{"test deletions", approvals, func(r *run) { r.testDeletes = []string{"a_test.go"} }, true, ""},
		{"approvals off", approvalsOff, func(r *run) {
			r.asks, r.testDeletes = oneAsk, []string{"a_test.go"}
		}, false, ""},
		{"approvals off still asks about a possible secret", approvalsOff, func(r *run) {
			r.secretHits = []secrets.Hit{oneHit}
		}, true, "1 possible secret"},
		{"the branch turning approvals off still asks", approvals, func(r *run) {
			off, _ := approvalsAsk(config.ApprovalsAsk, config.ApprovalsOff)
			r.asks, r.testDeletes = []ask{off}, []string{"a_test.go"}
		}, true, "turning approvals off and deleting 1 test file"},
		{"approved", approvals, func(r *run) {
			r.asks, r.secretHits = oneAsk, []secrets.Hit{oneHit}
			r.approved = withApprovals(nil, r.pendingItems(), "2026-12-01 09:00")
		}, false, ""},
		{"approved, then a test file deleted too", approvals, func(r *run) {
			r.asks = oneAsk
			r.approved = withApprovals(nil, r.pendingItems(), "2026-12-01 09:00")
			r.testDeletes = []string{"a_test.go"}
		}, true, "deleting 1 test file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, _ := fakeRun(t, tc.config)
			tc.set(r)
			if got := r.needsApproval(); got != tc.want {
				t.Errorf("needsApproval() = %v, want %v", got, tc.want)
			}
			if got := parts(r.waiting()); tc.parts != "" && got != tc.parts {
				t.Errorf("parts() = %q, want %q", got, tc.parts)
			}
		})
	}
}

// An approval holds for exactly what it approved: the rest of the branch
// may change, but a changed run file, reviewer or secret line asks again,
// and a secret's line may move.
func TestItemKeys(t *testing.T) {
	t.Parallel()
	key := func(asks []ask, deletes []string, hits []secrets.Hit) string {
		return pendingItems(asks, deletes, nil, hits, true)[0].Key
	}
	makefile := ask{Part: "the change to Makefile", Detail: "Makefile changed", Key: "Makefile changed\x00test: go test"}
	edited := makefile
	edited.Key = "Makefile changed\x00test: true"
	moved := oneHit
	moved.Line = 40
	other := oneHit
	other.Sum = "s2"
	for _, tc := range []struct {
		name string
		a, b string
		same bool
	}{
		{"the same ask", key([]ask{makefile}, nil, nil), key([]ask{makefile}, nil, nil), true},
		{"the run file edited again", key([]ask{makefile}, nil, nil), key([]ask{edited}, nil, nil), false},
		{"an ask without a key is its detail", key(oneAsk, nil, nil), itemKey(kindAsk, oneAsk[0].Detail), true},
		{"a secret's line moved", key(nil, nil, []secrets.Hit{oneHit}), key(nil, nil, []secrets.Hit{moved}), true},
		{"another line", key(nil, nil, []secrets.Hit{oneHit}), key(nil, nil, []secrets.Hit{other}), false},
		{"a test file and an ask of the same text", key(nil, []string{"x"}, nil), key([]ask{{Detail: "x"}}, nil, nil), false},
	} {
		if (tc.a == tc.b) != tc.same {
			t.Errorf("%s: same %v", tc.name, tc.a == tc.b)
		}
	}
	// A deleted test file is keyed by its content on main too.
	before := pendingItems(nil, []string{"a_test.go"}, map[string][]byte{"a_test.go": []byte("v1")}, nil, true)[0].Key
	after := pendingItems(nil, []string{"a_test.go"}, map[string][]byte{"a_test.go": []byte("v2")}, nil, true)[0].Key
	again := pendingItems(nil, []string{"a_test.go"}, map[string][]byte{"a_test.go": []byte("v1")}, nil, true)[0].Key
	if before == after || before != again {
		t.Errorf("test file keys: v1 %s, v2 %s, v1 again %s", before, after, again)
	}
}

// The approvals file: reeve done reads it, keeps it out of the agent's
// reach, and reeve approve adds to it.
func TestApprovalsRoundTrip(t *testing.T) {
	testenv.Integration(t) // the file system: .git/reeve/'s files
	t.Parallel()
	w := &state.WorkDir{Dir: filepath.Join(t.TempDir(), "reeve")}
	if got, err := loadApprovals(w, "feature/x"); err != nil || got != nil {
		t.Fatalf("none yet: %v %v", got, err)
	}
	want := withApprovals(nil, pendingItems(oneAsk, nil, nil, nil, true), "2026-12-01 09:00")
	if err := saveApprovals(w, "feature/x", want); err != nil {
		t.Fatal(err)
	}
	if got, err := loadApprovals(w, "feature/x"); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v %v", got, err)
	}
	if err := writePending(w, "feature/x", pendingFile{Head: "h", Items: pendingItems(oneAsk, nil, nil, nil, true)}); err != nil {
		t.Fatal(err)
	}
	if p, err := loadPending(w, "feature/x"); err != nil || len(p.Items) != 1 || p.Head != "h" {
		t.Fatalf("pending %+v %v", p, err)
	}
	if err := writePending(w, "feature/x", pendingFile{Head: "h"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.Pending("feature/x")); !os.IsNotExist(err) {
		t.Errorf("nothing pending leaves the file: %v", err)
	}
}

// Boundary: git, which recordApprovals reads main through. With approvals:
// off what it would ask goes into the report's notes.
func TestRecordApprovalsNotesWhenOff(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	r := openRun(t, approvalsOff)
	r.testDeletes = []string{"a_test.go"}
	if err := r.recordApprovals(); err != nil {
		t.Fatal(err)
	}
	want := []string{"this branch deletes 1 test file main has, not asked (approvals: off): a_test.go"}
	if !reflect.DeepEqual(r.notes, want) {
		t.Errorf("notes %q", r.notes)
	}
}

func TestUnaskedNotes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		asks    []ask
		deletes []string
		want    []string
	}{
		{"nothing", nil, nil, nil},
		{"asks", oneAsk, nil, []string{
			"changes to what the checks run, not asked (approvals: off): Makefile changed on this branch, and main's test (make) run it"}},
		{"test deletions", nil, []string{"a_test.go", "b_test.go"}, []string{
			"this branch deletes 2 test files main has, not asked (approvals: off): a_test.go, b_test.go"}},
		{"both", oneAsk, []string{"a_test.go"}, []string{
			"changes to what the checks run, not asked (approvals: off): Makefile changed on this branch, and main's test (make) run it",
			"this branch deletes 1 test file main has, not asked (approvals: off): a_test.go"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := unaskedNotes(tc.asks, tc.deletes); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q", got)
			}
		})
	}
}

// A run that stopped before it read all of the branch's changes leaves the
// pending file as it was: it doesn't know what waits.
func TestSavePendingOnlyOnceRead(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, approvals)
	if err := writePending(r.work, r.branch, pendingFile{Head: "h", Items: pendingItems(oneAsk, nil, nil, nil, true)}); err != nil {
		t.Fatal(err)
	}
	r.headSHA = "h2" // read, but the rest wasn't
	r.savePending()
	if p, _ := loadPending(r.work, r.branch); len(p.Items) != 1 || p.Head != "h" {
		t.Fatalf("a half-read run changed the pending file: %+v", p)
	}
	r.read = true
	r.savePending()
	if _, err := os.Stat(r.work.Pending(r.branch)); !os.IsNotExist(err) {
		t.Errorf("a full run with nothing waiting left the file: %v", err)
	}
}

func TestStalePending(t *testing.T) {
	t.Parallel()
	items := pendingItems(oneAsk, nil, nil, nil, true)
	if err := stalePending(pendingFile{Head: "aaa", Items: items}, "aaa", "fix/y"); err != nil {
		t.Errorf("same commit: %v", err)
	}
	if err := stalePending(pendingFile{Head: "aaa"}, "bbb", "fix/y"); err != nil {
		t.Errorf("nothing waits: %v", err)
	}
	err := stalePending(pendingFile{Head: "aaaaaaaaaa", Items: items}, "bbbbbbbbbb", "fix/y")
	if err == nil || err.Error() != "the last reeve done on fix/y checked aaaaaaa, but the branch is at bbbbbbb now; run reeve done there again (the agent does), then reeve approve" {
		t.Errorf("moved: %v", err)
	}
}

func TestParts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		asks    []ask
		deletes []string
		hits    []secrets.Hit
		want    string
	}{
		{"an ask", oneAsk, nil, nil, "the change to Makefile"},
		{"an ask and test deletions", oneAsk, []string{"a_test.go"}, nil, "the change to Makefile and deleting 1 test file"},
		{"test deletions", nil, []string{"a_test.go", "b_test.go"}, nil, "deleting 2 test files"},
		{"all three", oneAsk, []string{"a_test.go"}, []secrets.Hit{oneHit, oneHit}, "the change to Makefile and deleting 1 test file and 2 possible secrets"},
	} {
		if got := parts(pendingItems(tc.asks, tc.deletes, nil, tc.hits, true)); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

func TestView(t *testing.T) {
	t.Parallel()
	got := view(pendingItems(oneAsk, []string{"x/a_test.go\x1b"}, nil, []secrets.Hit{oneHit}, true))
	want := "\nChanges to what the checks run:\n  Makefile changed on this branch, and main's test (make) run it\n" +
		"\nTest files main has that this branch deletes or renames away:\n  x/a_test.go\\x1b\n" +
		"\nPossible secrets this branch adds (approve only false positives):\n  a.json:3: aws-access-key\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := view(nil); got != "" {
		t.Errorf("nothing pending: %q", got)
	}
}

func TestApprovedRecords(t *testing.T) {
	t.Parallel()
	items := pendingItems(oneAsk, []string{"a_test.go"}, nil, nil, true)
	approved := withApprovals(nil, items[:1], "2026-12-01 09:00")
	want := []string{"Makefile changed on this branch, and main's test (make) run it: approved with reeve approve at 2026-12-01 09:00"}
	if got := approvedRecords(items, approved); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestWaitForYou(t *testing.T) {
	t.Parallel()
	r, out := fakeRun(t, approvals)
	r.asks = oneAsk
	if code := r.waitForYou(); code != ExitNeedsYou {
		t.Fatalf("code %d", code)
	}
	if want := "Needs you: the change to Makefile to approve. The human runs `reeve approve feature/x` in their terminal; then run reeve done again.\n"; !strings.HasSuffix(out.String(), want) {
		t.Errorf("out %q", out.String())
	}
	if s := r.steps[0]; s.Name != "approval" || s.Status != Wait || s.Note != "needs you" {
		t.Errorf("step %+v", s)
	}
}

// The step's line comes first, then the held verdict, then "Needs you", so
// the verdict isn't followed by more step lines.
func TestNeedsYouText(t *testing.T) {
	t.Parallel()
	s := Step{Name: "approval", Status: Wait, Note: "needs you"}
	held := []string{"reeve done: the checks passed; the push waits for your approval"}
	needs := "Needs you: deleting 1 test file to approve. The human runs `reeve approve fix/y` in their terminal; then run reeve done again.\n"
	for _, tc := range []struct {
		name string
		held []string
		want string
	}{
		{"with the verdict", held, "wait    approval                  0.0s  needs you\n" + held[0] + "\n" + needs},
		{"nothing held", nil, "wait    approval                  0.0s  needs you\n" + needs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := needsYouText(s, tc.held, "deleting 1 test file", approveHint("fix/y", time.Time{}, false)); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}
