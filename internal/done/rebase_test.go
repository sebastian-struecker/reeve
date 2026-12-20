package done

import (
	"bytes"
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

// Boundary: git. done brings main up to date before it reads it, so the
// rebase starts from the moved main; a main left behind is a warning, and
// a draft doesn't sync.
func TestDoneSyncsMainFirst(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	testenv.Git(t, dir, "checkout", "-q", "main")
	testenv.Write(t, filepath.Join(dir, "merged.txt"), "merged\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "merged on the remote")
	merged := testenv.Git(t, dir, "rev-parse", "HEAD")
	testenv.Git(t, dir, "reset", "-q", "--hard", "HEAD~1")
	testenv.Git(t, dir, "checkout", "-q", "feature/x")

	var calls int
	sync := func(line string, ok bool) func(string) (string, bool, string) {
		return func(root string) (string, bool, string) {
			calls++
			if ok {
				testenv.Git(t, root, "branch", "-f", "main", merged)
			}
			return line, ok, ""
		}
	}
	run := func(o Options) string {
		var out bytes.Buffer
		o.Dir, o.Stdout, o.Stderr = dir, &out, &out
		Run(o)
		return out.String()
	}

	if out := run(Options{Draft: true, SyncMain: sync("x", true)}); calls != 0 || strings.Contains(out, "sync main") {
		t.Fatalf("a draft synced main:\n%s", out)
	}
	out := run(Options{Draft: true}) // nil: nothing to sync
	if strings.Contains(out, "sync main") {
		t.Fatalf("no SyncMain:\n%s", out)
	}
	out = run(Options{SyncMain: sync("main stays as it is: offline", false)})
	if !strings.Contains(out, "warning sync main") || !strings.Contains(out, "main stays as it is: offline") {
		t.Fatalf("main left behind:\n%s", out)
	}
	out = run(Options{SyncMain: sync("main updated", true)})
	if lines := strings.Split(out, "\n"); !strings.HasPrefix(lines[0], "ok      sync main") || !strings.Contains(lines[0], "main updated") {
		t.Fatalf("sync isn't the first step:\n%s", out)
	}
	if log := testenv.Git(t, dir, "log", "--format=%s"); !strings.Contains(log, "merged on the remote") {
		t.Fatalf("the branch wasn't rebased on the synced main:\n%s", out)
	}
}
