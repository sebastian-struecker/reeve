package done

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestTestDeletes(t *testing.T) {
	t.Parallel()
	isTest := func(p string) bool { return strings.HasSuffix(p, "_test.go") }
	got := testDeletes([]gitx.Deletion{
		{Path: "a_test.go"},                    // deleted
		{Path: "b_test.go", To: "b.go"},        // renamed away
		{Path: "c_test.go", To: "x/c_test.go"}, // test to test: free
		{Path: "main.go"},                      // not a test
		{Path: "util.go", To: "util_test.go"},  // not a test on main
	}, isTest)
	if want := []string{"a_test.go", "b_test.go"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestTestFilesNote(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		deletes   []string
		open      []string
		asks      bool
		status    Status
		note, out string
	}{
		{"none", nil, nil, true, OK, "none deleted", ""},
		{"asked", []string{"a_test.go", "b_test.go"}, []string{"a_test.go", "b_test.go"}, true, Wait, "2 deleted: needs your approval", "a_test.go\nb_test.go"},
		{"some approved", []string{"a_test.go", "b_test.go"}, []string{"b_test.go"}, true, Wait, "2 deleted: 1 needs your approval", "b_test.go"},
		{"all approved", []string{"a_test.go"}, nil, true, OK, "1 deleted, approved by you", "a_test.go"},
		{"approvals off", []string{"a_test.go"}, []string{"a_test.go"}, false, OK, "1 deleted", ""},
	} {
		if status, note, out := testFilesNote(tc.deletes, tc.open, tc.asks); status != tc.status || note != tc.note || out != tc.out {
			t.Errorf("%s: %s %q %q", tc.name, status, note, out)
		}
	}
}

// Boundary: a deleted test file read from git against main; without a
// terminal the run hands over for the human's approval.
func TestDeletingATestFileNeedsYou(t *testing.T) {
	testenv.Integration(t)
	dir := deletedTestSession(t)
	code, out, errs := runDone(t, dir)
	if code != ExitNeedsYou || !strings.Contains(out, "1 deleted: needs your approval") || !strings.Contains(out, "Needs you: deleting 1 test file to approve") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	w, _ := state.Open(dir)
	var o state.Outcome
	if _, err := state.ReadJSON(w.Outcome("feature/x"), &o); err != nil || o.State != "waiting for your approval" || o.Head != testenv.Git(t, dir, "rev-parse", "HEAD") {
		t.Errorf("outcome %+v, %v", o, err)
	}
}

// deletedTestSession is a session branch that deletes a test file main has.
func deletedTestSession(t *testing.T) string {
	t.Helper()
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\ntests: [\"**/*_test.go\"]\n")
	testenv.Git(t, dir, "checkout", "-q", "main")
	testenv.Write(t, filepath.Join(dir, "x_test.go"), "package x\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "a test")
	testenv.Git(t, dir, "checkout", "-q", "feature/x")
	testenv.Git(t, dir, "rebase", "-q", "main")
	testenv.Git(t, dir, "rm", "-q", "x_test.go")
	testenv.Git(t, dir, "commit", "-q", "-m", "drop the test")
	return dir
}

// runWaiting runs reeve done with five minutes to wait; human runs on the
// first poll.
func runWaiting(t *testing.T, dir string, human func(now func() time.Time)) (int, string, string) {
	t.Helper()
	clock := newFakeClock()
	polls := 0
	sleep := func(d time.Duration) {
		clock.sleep(d)
		if polls++; polls == 1 {
			human(clock.now)
		}
	}
	var out, errb bytes.Buffer
	code := Run(Options{Dir: dir, Stdout: &out, Stderr: &errb, ApprovalUntil: clock.now().Add(5 * time.Minute), deps: deps{now: clock.now, sleep: sleep}})
	return code, out.String(), errb.String()
}

// Boundary: git and .git/reeve/ as reeve approve, run while reeve done
// waits, writes them; the waiting run then finishes.
func TestWaitingRunTakesTheApproval(t *testing.T) {
	testenv.Integration(t)
	dir := deletedTestSession(t)
	var human bytes.Buffer
	code, out, errs := runWaiting(t, dir, func(now func() time.Time) {
		if _, err := Approve(ApproveOptions{Dir: dir, Branch: "feature/x", TTY: true, Stdin: strings.NewReader("y\n"), Stdout: &human, Now: now}); err != nil {
			t.Error(err)
		}
	})
	if code != ExitOK || !strings.Contains(out, "reeve done waits for it until") ||
		!strings.Contains(out, "approved by you while reeve done waited") || !strings.Contains(human.String(), "Approved 1 item.") {
		t.Fatalf("exit %d\n%s\n%s\nhuman:\n%s", code, out, errs, human.String())
	}
	w, _ := state.Open(dir)
	if p, err := w.LoadPending("feature/x"); err != nil || len(p.Items) != 0 {
		t.Errorf("pending left %+v %v", p, err)
	}
	if report, _ := os.ReadFile(w.Report("feature/x")); !strings.Contains(string(report), "1 deleted, approved by you") {
		t.Errorf("report:\n%s", report)
	}
}

// Boundary: git, for a commit made while reeve done waits; the approval
// that follows doesn't push it unchecked.
func TestWaitingRunRefusesAMovedBranch(t *testing.T) {
	testenv.Integration(t)
	dir := deletedTestSession(t)
	code, out, errs := runWaiting(t, dir, func(now func() time.Time) {
		testenv.Write(t, filepath.Join(dir, "more.txt"), "unchecked\n")
		testenv.Git(t, dir, "add", ".")
		testenv.Git(t, dir, "commit", "-q", "-m", "more")
		w, _ := state.Open(dir)
		p, err := w.LoadPending("feature/x")
		if err == nil {
			err = w.SaveApprovals("feature/x", state.WithApprovals(nil, p.Items, "now", ""))
		}
		if err != nil {
			t.Error(err)
		}
	})
	if code != ExitFail || !strings.Contains(errs, "feature/x moved while reeve done waited") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
}
