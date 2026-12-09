package done

import (
	"bytes"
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
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\ntests: [\"**/*_test.go\"]\n")
	testenv.Git(t, dir, "checkout", "-q", "main")
	testenv.Write(t, filepath.Join(dir, "x_test.go"), "package x\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "a test")
	testenv.Git(t, dir, "checkout", "-q", "feature/x")
	testenv.Git(t, dir, "rebase", "-q", "main")
	testenv.Git(t, dir, "rm", "-q", "x_test.go")
	testenv.Git(t, dir, "commit", "-q", "-m", "drop the test")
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

// Boundary: git and .git/reeve/ as reeve approve, run while reeve done
// waits, writes them; the waiting run then finishes.
func TestWaitingRunTakesTheApproval(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\ntests: [\"**/*_test.go\"]\n")
	testenv.Git(t, dir, "checkout", "-q", "main")
	testenv.Write(t, filepath.Join(dir, "x_test.go"), "package x\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "a test")
	testenv.Git(t, dir, "checkout", "-q", "feature/x")
	testenv.Git(t, dir, "rebase", "-q", "main")
	testenv.Git(t, dir, "rm", "-q", "x_test.go")
	testenv.Git(t, dir, "commit", "-q", "-m", "drop the test")
	clock := newFakeClock()
	var human bytes.Buffer
	sleep := func(d time.Duration) {
		clock.sleep(d)
		if human.Len() == 0 {
			_, err := Approve(ApproveOptions{Dir: dir, Branch: "feature/x", TTY: true, Stdin: strings.NewReader("y\n"), Stdout: &human, Now: clock.now})
			if err != nil {
				t.Error(err)
			}
		}
	}
	var out, errb bytes.Buffer
	code := Run(Options{Dir: dir, Stdout: &out, Stderr: &errb, ApprovalWait: 5 * time.Minute, deps: deps{now: clock.now, sleep: sleep}})
	if code != ExitOK || !strings.Contains(out.String(), "reeve done waits for it until") ||
		!strings.Contains(out.String(), "approved by you while reeve done waited") || !strings.Contains(human.String(), "Approved 1 item.") {
		t.Fatalf("exit %d\n%s\n%s\nhuman:\n%s", code, out.String(), errb.String(), human.String())
	}
	w, _ := state.Open(dir)
	if p, err := loadPending(w, "feature/x"); err != nil || len(p.Items) != 0 {
		t.Errorf("pending left %+v %v", p, err)
	}
}
