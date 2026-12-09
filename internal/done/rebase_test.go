package done

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: git rebase stopping on a conflict, and git rebase --abort.
func TestRebaseConflictLeavesTheBranchAsItWas(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	testenv.Git(t, dir, "checkout", "-q", "main")
	testenv.Write(t, filepath.Join(dir, "work.txt"), "main\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "main writes work.txt too")
	testenv.Git(t, dir, "checkout", "-q", "feature/x")
	head := testenv.Git(t, dir, "rev-parse", "HEAD")

	code, out, errs := runDone(t, dir)
	if code != ExitFail || !strings.Contains(out, "failed  rebase on main") ||
		!strings.Contains(errs, "rebase on main stopped on a conflict in: work.txt\nThe rebase was aborted; the branch is as it was.") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	if now := testenv.Git(t, dir, "rev-parse", "HEAD"); now != head {
		t.Errorf("HEAD moved: %s, was %s", now, head)
	}
	if st := testenv.Git(t, dir, "status", "--porcelain"); st != "" {
		t.Errorf("the worktree isn't clean:\n%s", st)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "rebase-merge")); !os.IsNotExist(err) {
		t.Errorf("a rebase is still in progress: %v", err)
	}
}

func TestRebaseOutput(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"never started", boom, "rebase on main failed: boom"},
		{"not stopped", &gitx.RebaseError{Err: boom}, "rebase on main failed: boom"},
		{"abort failed", &gitx.RebaseError{Err: boom, Stopped: true, AbortErr: errors.New("stuck")},
			"rebase on main failed (boom), and so did git rebase --abort (stuck); check the worktree by hand"},
		{"conflict", &gitx.RebaseError{Err: boom, Stopped: true, Conflicts: []string{"a.txt", "b.txt"}},
			"rebase on main stopped on a conflict in: a.txt, b.txt\nThe rebase was aborted; the branch is as it was. Rebase by hand (git rebase main), resolve, commit, and rerun reeve done."},
		{"stopped without conflicts", &gitx.RebaseError{Err: boom, Stopped: true},
			"rebase on main failed (boom); it was aborted and the branch is as it was"},
	} {
		if got := rebaseOutput(tc.err); got != tc.want {
			t.Errorf("%s:\n%s", tc.name, got)
		}
	}
}
