package state

import (
	"os"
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

// notMerged fails unless IsMerged says branch isn't merged, for why.
func notMerged(t *testing.T, repo, branch, why string) {
	t.Helper()
	if m, got, err := IsMerged(repo, branch); err != nil || m || got != why {
		t.Fatalf("merged=%v why=%q err=%v, want not merged: %q", m, got, err, why)
	}
}

func TestIsMergedIdleSessionFastForwardedToMain(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")
	testenv.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "on main")
	testenv.Git(t, wt, "merge", "-q", "--ff-only", "main")
	notMerged(t, repo, "feature/x", "its reflog shows no commit made on it")
}

func TestIsMergedNeedsBase(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")
	testenv.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "work")
	testenv.Git(t, repo, "merge", "-q", "--ff-only", "feature/x")
	testenv.Git(t, repo, "config", "--unset", "branch.feature/x.reeve-base")
	notMerged(t, repo, "feature/x", "it has no reeve-base, the commit reeve start branched from")
}

func TestIsMergedNeedsReflogEvidence(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")
	testenv.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "work")
	testenv.Git(t, repo, "merge", "-q", "--ff-only", "feature/x")
	testenv.Git(t, repo, "reflog", "expire", "--expire=all", "--all")
	notMerged(t, repo, "feature/x", "its reflog shows no commit made on it")
}

func TestIsMerged(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := startSession(t, repo, "feature/x")

	notMerged(t, repo, "feature/x", "it has no commits of its own") // fresh
	// main moves on; the branch still holds no work: not merged.
	testenv.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "on main")
	notMerged(t, repo, "feature/x", "it has no commits of its own")
	// Work on the branch: not merged until main has it.
	testenv.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "work")
	notMerged(t, repo, "feature/x", "it changes no file")
	testenv.Git(t, repo, "merge", "-q", "--no-edit", "feature/x")
	if m, why, err := IsMerged(repo, "feature/x"); err != nil || !m || why != "" {
		t.Fatalf("after merge: merged=%v why=%q err=%v", m, why, err)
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
	if m, why, err := IsMerged(repo, "feature/x"); err != nil || !m || why != "" {
		t.Fatalf("squash-merged: merged=%v why=%q err=%v", m, why, err)
	}
	testenv.Write(t, filepath.Join(wt, "b.txt"), "b")
	testenv.Git(t, wt, "add", "b.txt")
	testenv.Git(t, wt, "commit", "-q", "-m", "more work")
	notMerged(t, repo, "feature/x", "merging it into main would change b.txt")
}

// A conflict git names no file for (a split directory rename) still keeps
// the branch unmerged: main lacks the file the branch adds.
func TestIsMergedConflictNamingNoFile(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{"a/x": "x\n", "a/y": "y\n"})
	wt := startSession(t, repo, "feature/x")
	testenv.Write(t, filepath.Join(wt, "a", "z"), "z\n")
	testenv.Git(t, wt, "add", "a/z")
	testenv.Git(t, wt, "commit", "-q", "-m", "add a/z")
	for _, d := range []string{"b", "c"} {
		if err := os.Mkdir(filepath.Join(repo, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testenv.Git(t, repo, "mv", "a/x", "b/x")
	testenv.Git(t, repo, "mv", "a/y", "c/y")
	testenv.Git(t, repo, "commit", "-q", "-m", "split a")
	notMerged(t, repo, "feature/x", "merging it into main conflicts")
}

func TestMergeReason(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		m    gitx.MergeCheck
		want string
	}{
		{"changes nothing", gitx.MergeCheck{Same: true}, ""},
		{"changes", gitx.MergeCheck{Files: []string{"a.go"}}, "merging it into main would change a.go"},
		{"a change no diff shows", gitx.MergeCheck{}, "merging it into main would change it"},
		{"conflicts", gitx.MergeCheck{Conflict: true, Files: []string{"b.go"}}, "merging it into main conflicts in b.go"},
		{"a conflict naming no file", gitx.MergeCheck{Conflict: true}, "merging it into main conflicts"},
	} {
		if got := mergeReason(tc.m); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

func TestFileList(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		files []string
		want  string
	}{
		{[]string{"a"}, "a"},
		{[]string{"a", "b", "c"}, "a, b, c"},
		{[]string{"a", "b", "c", "d", "e"}, "a, b, c and 2 more"},
	} {
		if got := fileList(tc.files); got != tc.want {
			t.Errorf("%q: %q", tc.files, got)
		}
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
		{Repo: repo, Branch: "feature/x", Type: "feature", Worktree: realWt, Outcome: "pushed", Moved: true,
			NotMerged: "it changes no file"},
		{Repo: repo, Branch: "fix/y", Type: "fix", Report: w.Report("fix/y"), Outcome: "pushed",
			NotMerged: "it has no reeve-base, the commit reeve start branched from"},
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
