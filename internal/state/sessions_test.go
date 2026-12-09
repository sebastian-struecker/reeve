package state

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// startSession does what reeve start does: worktree, reeve-type and reeve-base.
func startSession(t *testing.T, repo, branch string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), sanitizeBranch(branch))
	testenv.Git(t, repo, "worktree", "add", "-q", "--no-track", "-b", branch, wt, "refs/heads/main")
	if err := SetType(repo, branch, "feature"); err != nil {
		t.Fatal(err)
	}
	if err := SetBase(repo, branch, testenv.Git(t, repo, "rev-parse", "main")); err != nil {
		t.Fatal(err)
	}
	return wt
}

func TestIsMergedIdleSessionFastForwardedToMain(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")
	testenv.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "on main")
	testenv.Git(t, wt, "merge", "-q", "--ff-only", "main")
	if m, err := IsMerged(repo, "feature/x"); err != nil || m {
		t.Fatalf("idle session synced with main: merged=%v err=%v", m, err)
	}
}

func TestIsMergedNeedsBase(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")
	testenv.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "work")
	testenv.Git(t, repo, "merge", "-q", "--ff-only", "feature/x")
	testenv.Git(t, repo, "config", "--unset", "branch.feature/x.reeve-base")
	if m, err := IsMerged(repo, "feature/x"); err != nil || m {
		t.Fatalf("no reeve-base: merged=%v err=%v", m, err)
	}
}

func TestIsMergedNeedsReflogEvidence(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")
	testenv.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "work")
	testenv.Git(t, repo, "merge", "-q", "--ff-only", "feature/x")
	testenv.Git(t, repo, "reflog", "expire", "--expire=all", "--all")
	if m, err := IsMerged(repo, "feature/x"); err != nil || m {
		t.Fatalf("no reflog: merged=%v err=%v", m, err)
	}
}

func TestIsMerged(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")

	if m, err := IsMerged(repo, "feature/x"); err != nil || m {
		t.Fatalf("fresh branch: merged=%v err=%v", m, err)
	}
	// main moves on; the branch still holds no work: not merged.
	testenv.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "on main")
	if m, err := IsMerged(repo, "feature/x"); err != nil || m {
		t.Fatalf("idle branch behind main: merged=%v err=%v", m, err)
	}
	// Work on the branch: not merged until main has it.
	testenv.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "work")
	if m, err := IsMerged(repo, "feature/x"); err != nil || m {
		t.Fatalf("unmerged work: merged=%v err=%v", m, err)
	}
	testenv.Git(t, repo, "merge", "-q", "--no-edit", "feature/x")
	if m, err := IsMerged(repo, "feature/x"); err != nil || !m {
		t.Fatalf("after merge: merged=%v err=%v", m, err)
	}
}

func TestIsMergedSquashed(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")
	testenv.Write(t, filepath.Join(wt, "a.txt"), "a")
	testenv.Git(t, wt, "add", "a.txt")
	testenv.Git(t, wt, "commit", "-q", "-m", "work")
	testenv.Git(t, repo, "merge", "-q", "--squash", "feature/x")
	testenv.Git(t, repo, "commit", "-q", "-m", "squashed")
	if m, err := IsMerged(repo, "feature/x"); err != nil || !m {
		t.Fatalf("squash-merged: merged=%v err=%v", m, err)
	}
	testenv.Write(t, filepath.Join(wt, "b.txt"), "b")
	testenv.Git(t, wt, "add", "b.txt")
	testenv.Git(t, wt, "commit", "-q", "-m", "more work")
	if m, err := IsMerged(repo, "feature/x"); err != nil || m {
		t.Fatalf("work after the squash: merged=%v err=%v", m, err)
	}
}

func TestListSessions(t *testing.T) {
	testenv.Integration(t) // git and the file system
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")
	testenv.Git(t, repo, "branch", "fix/y")
	if err := SetType(repo, "fix/y", "fix"); err != nil {
		t.Fatal(err)
	}
	if err := SetType(repo, "chore/gone", "chore"); err != nil { // its branch was deleted
		t.Fatal(err)
	}
	testenv.Git(t, repo, "branch", "plain")
	w, _ := Open(repo)
	testenv.Write(t, w.Report("fix/y"), "# report\n")
	testenv.Write(t, w.Outcome("fix/y"), `{"state": "pushed", "head": "`+testenv.Git(t, repo, "rev-parse", "fix/y")+`"}`)
	// feature/x gets a commit after its last done.
	testenv.Write(t, w.Outcome("feature/x"), `{"state": "pushed", "head": "`+testenv.Git(t, wt, "rev-parse", "HEAD")+`"}`)
	testenv.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "more")

	got, err := ListSessions(wt)
	if err != nil {
		t.Fatal(err)
	}
	realWt, _ := filepath.EvalSymlinks(wt)
	want := []Session{
		{Repo: repo, Branch: "feature/x", Type: "feature", Worktree: realWt, Outcome: "pushed", Moved: true},
		{Repo: repo, Branch: "fix/y", Type: "fix", Report: w.Report("fix/y"), Outcome: "pushed"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestWorktreeOf(t *testing.T) {
	t.Parallel()
	got := worktreeOf([]gitx.Worktree{{Path: "/r", Branch: "main"}, {Path: "/d"}, {Path: "/wt", Branch: "feature/x"}})
	if want := map[string]string{"main": "/r", "feature/x": "/wt"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v; a detached worktree has no branch", got)
	}
}

func TestOwnWork(t *testing.T) {
	t.Parallel()
	tests := []struct {
		subject string
		want    bool
	}{
		{"commit: work", true},
		{"commit (amend): work", true},
		{"commit (merge): Merge branch 'main'", true},
		{"cherry-pick: fix", true},
		{`revert: Revert "x"`, true},
		{"merge main: Merge made by the 'ort' strategy.", true},
		{"merge main: Fast-forward", false},
		{"branch: Created from refs/heads/main", false},
		{"reset: moving to HEAD~1", false},
		{"rebase (finish): refs/heads/x onto abc", false},
	}
	for _, tt := range tests {
		t.Run(tt.subject, func(t *testing.T) {
			t.Parallel()
			if got := ownWork(tt.subject); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidType(t *testing.T) {
	t.Parallel()
	for _, typ := range TaskTypes {
		if !ValidType(typ) {
			t.Errorf("%s is a task type", typ)
		}
	}
	for _, typ := range []string{"", "Fix", "bug"} {
		if ValidType(typ) {
			t.Errorf("%q is not a task type", typ)
		}
	}
}
