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
	oneAsk       = []ask{plainAsk("the change to Makefile", "Makefile changed on this branch, and main's test (make) run it")}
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
			r.approved = state.WithApprovals(nil, r.items(), "2026-12-01 09:00", "")
		}, false, ""},
		{"approved, then a test file deleted too", approvals, func(r *run) {
			r.asks = oneAsk
			r.approved = state.WithApprovals(nil, r.items(), "2026-12-01 09:00", "")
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
		return allItems(asks, deletes, hits)[0].Key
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
		{"a secret's line moved", key(nil, nil, []secrets.Hit{oneHit}), key(nil, nil, []secrets.Hit{moved}), true},
		{"another line", key(nil, nil, []secrets.Hit{oneHit}), key(nil, nil, []secrets.Hit{other}), false},
		{"a test file and an ask of the same text", key(nil, []string{"x"}, nil), key([]ask{plainAsk("x", "x")}, nil, nil), false},
	} {
		if (tc.a == tc.b) != tc.same {
			t.Errorf("%s: same %v", tc.name, tc.a == tc.b)
		}
	}
	// A deleted test file is keyed by its content on main too.
	before := testItems([]string{"a_test.go"}, map[string][]byte{"a_test.go": []byte("v1")})[0].Key
	after := testItems([]string{"a_test.go"}, map[string][]byte{"a_test.go": []byte("v2")})[0].Key
	again := testItems([]string{"a_test.go"}, map[string][]byte{"a_test.go": []byte("v1")})[0].Key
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
	if got, err := w.LoadApprovals("feature/x"); err != nil || got != nil {
		t.Fatalf("none yet: %v %v", got, err)
	}
	want := state.WithApprovals(nil, allItems(oneAsk, nil, nil), "2026-12-01 09:00", "")
	if err := w.SaveApprovals("feature/x", want); err != nil {
		t.Fatal(err)
	}
	if got, err := w.LoadApprovals("feature/x"); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v %v", got, err)
	}
	if err := w.SavePending("feature/x", state.Pending{Head: "h", Items: allItems(oneAsk, nil, nil)}); err != nil {
		t.Fatal(err)
	}
	if p, err := w.LoadPending("feature/x"); err != nil || len(p.Items) != 1 || p.Head != "h" {
		t.Fatalf("pending %+v %v", p, err)
	}
	if err := w.SavePending("feature/x", state.Pending{Head: "h"}); err != nil {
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
			"changes to the checks, the rules or a protected file, not asked (approvals: off): Makefile changed on this branch, and main's test (make) run it"}},
		{"test deletions", nil, []string{"a_test.go", "b_test.go"}, []string{
			"this branch deletes 2 test files main has, not asked (approvals: off): a_test.go, b_test.go"}},
		{"both", oneAsk, []string{"a_test.go"}, []string{
			"changes to the checks, the rules or a protected file, not asked (approvals: off): Makefile changed on this branch, and main's test (make) run it",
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
	if err := r.work.SavePending(r.branch, state.Pending{Head: "h", Items: allItems(oneAsk, nil, nil)}); err != nil {
		t.Fatal(err)
	}
	r.headSHA = "h2" // read, but the rest wasn't
	r.savePending()
	if p, _ := r.work.LoadPending(r.branch); len(p.Items) != 1 || p.Head != "h" {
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
	items := allItems(oneAsk, nil, nil)
	if err := stalePending(state.Pending{Head: "aaa", Items: items}, "aaa", "fix/y"); err != nil {
		t.Errorf("same commit: %v", err)
	}
	if err := stalePending(state.Pending{Head: "aaa"}, "bbb", "fix/y"); err != nil {
		t.Errorf("nothing waits: %v", err)
	}
	err := stalePending(state.Pending{Head: "aaaaaaaaaa", Items: items}, "bbbbbbbbbb", "fix/y")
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
		if got := parts(allItems(tc.asks, tc.deletes, tc.hits)); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

func TestView(t *testing.T) {
	t.Parallel()
	got := view(allItems(oneAsk, []string{"x/a_test.go\x1b"}, []secrets.Hit{oneHit}))
	want := "\nChanges to the checks, the rules or a protected file:\n  Makefile changed on this branch, and main's test (make) run it\n" +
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
	items := allItems(oneAsk, []string{"a_test.go"}, nil)
	approved := state.WithApprovals(nil, items[:1], "2026-12-01 09:00", "")
	want := []string{"Makefile changed on this branch, and main's test (make) run it: approved with reeve approve at 2026-12-01 09:00"}
	if got := approvedRecords(items, approved); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	approved = state.WithApprovals(nil, items[1:], "2026-12-01 09:00", state.ViaSession)
	want = []string{"a_test.go: approved in the agent's session at 2026-12-01 09:00"}
	if got := approvedRecords(items, approved); !reflect.DeepEqual(got, want) {
		t.Errorf("in the session: got %q", got)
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
// With approvals: session an agent's run names the command that asks the
// human in its session, and doesn't wait; a human's run, or a change only
// the terminal approves, names reeve approve.
func TestWaitForYouInSession(t *testing.T) {
	t.Parallel()
	session := config.VersionLine() + "approvals: session\nreviewers: []\n"
	for _, tc := range []struct {
		name   string
		config string
		agent  bool
		asks   []ask
		want   string
	}{
		{"an agent's run", session, true, nil, "Ask the human in this session: run exactly this command, alone, described as `approve on feature/x: deleting test file a_test.go` or not at all"},
		{"a human's run", session, false, nil, "The human runs `reeve approve feature/x` in their terminal"},
		{"approvals: ask", approvals, true, nil, "The human runs `reeve approve feature/x` in their terminal"},
		{"a change only the terminal approves", session, true, []ask{{Part: "the change to Makefile", Detail: "d", Key: "k", Terminal: true}}, "The human runs `reeve approve feature/x` in their terminal"},
		{"says why not in the session", session, true, []ask{{Part: "the change to Makefile", Detail: "d", Key: "k", Terminal: true}}, "(Not in the session: the change to Makefile only the human approves, in their terminal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, out := fakeRun(t, tc.config)
			r.o.Agent, r.asks, r.testDeletes = tc.agent, tc.asks, []string{"a_test.go"}
			if code := r.waitForYou(); code != ExitNeedsYou || !strings.Contains(out.String(), tc.want) {
				t.Fatalf("code %d, out %q", code, out.String())
			}
			if tc.want[0] == 'A' && !strings.Contains(out.String(), "\n  reeve approve --in-session --id ") {
				t.Errorf("no command: %q", out.String())
			}
		})
	}
}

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

// An agent whose approval could be asked in the session hears of
// approvals: session; a human's run, a repo already on it and a change only
// the terminal approves don't.
func TestSessionOffNote(t *testing.T) {
	t.Parallel()
	test := state.Item{Kind: state.ItemTest, Shown: "a_test.go"}
	terminal := state.Item{Kind: state.ItemAsk, Shown: "Makefile", Terminal: true}
	for _, tc := range []struct {
		name  string
		agent bool
		a     config.Approvals
		items []state.Item
		want  bool
	}{
		{"an agent, approvals: ask", true, config.ApprovalsAsk, []state.Item{test}, true},
		{"an agent, approvals unset", true, "", []state.Item{test}, true},
		{"a human's run", false, config.ApprovalsAsk, []state.Item{test}, false},
		{"already session", true, config.ApprovalsSession, []state.Item{test}, false},
		{"a change only the terminal approves", true, config.ApprovalsAsk, []state.Item{test, terminal}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := sessionOffNote(tc.agent, tc.a, tc.items)
			if (got != "") != tc.want || (tc.want && !strings.Contains(got, "`approvals: session`")) {
				t.Errorf("got %q", got)
			}
		})
	}
}

// allItems are the items of asks, deletes (without main's content) and hits.
func allItems(asks []ask, deletes []string, hits []secrets.Hit) []state.Item {
	return append(append(askItems(asks), testItems(deletes, nil)...), secretItems(hits)...)
}
