package done

import (
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: the branch's flock in .git/reeve/, held by a running reeve done
// (this test's process stands in for it): a second one stops before it
// changes anything, and once the lock is free reeve done runs and gives it back.
func TestDoneWaitsForNoOtherDoneOnTheBranch(t *testing.T) {
	testenv.Integration(t)
	// Not parallel: a child another test forks shares the lock's open file
	// until it execs, so the lock can outlive its release for a moment.
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	w := mustWork(t, dir)
	release, err := w.LockDone("feature/x")
	if err != nil {
		t.Fatal(err)
	}
	code, out, errb := runDone(t, dir)
	if code != ExitFail || out != "" || !strings.Contains(errb, "another reeve done runs on this branch (feature/x, pid ") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errb)
	}
	release()
	if code, _, errb := runDone(t, dir); code != ExitOK {
		t.Fatalf("exit %d once free: %s", code, errb)
	}
	again, err := w.LockDone("feature/x")
	if err != nil {
		t.Fatalf("reeve done kept its lock: %v", err)
	}
	again()
}
