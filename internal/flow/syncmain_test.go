package flow

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestDecideMain(t *testing.T) {
	t.Parallel()
	behind := mainFacts{remote: "origin", local: "aaaaaaaaaa", theirs: "bbbbbbbbbb", behind: true}
	with := func(edit func(*mainFacts)) mainFacts {
		f := behind
		edit(&f)
		return f
	}
	for _, tc := range []struct {
		name string
		f    mainFacts
		step mainStep
		line string
	}{
		{"no remote", mainFacts{}, mainStay, ""},
		{"the fetch failed", with(func(f *mainFacts) { f.err = errors.New("can't fetch it from origin (offline)") }),
			mainStay, "main stays as it is: can't fetch it from origin (offline)"},
		{"up to date", with(func(f *mainFacts) { f.theirs, f.behind, f.ahead = f.local, true, true }), mainStay, ""},
		{"ahead of the remote", with(func(f *mainFacts) { f.behind, f.ahead = false, true }), mainStay, ""},
		{"diverged", with(func(f *mainFacts) { f.behind = false }),
			mainStay, "main stays as it is: it and origin's main have each got commits the other hasn't"},
		{"checked out with changes", with(func(f *mainFacts) { f.checkout, f.dirty = "/repo", true }),
			mainStay, "main stays as it is: origin's main is ahead, but /repo has uncommitted changes"},
		{"checked out and clean", with(func(f *mainFacts) { f.checkout = "/repo" }),
			mainCheckout, "main updated to origin's main (bbbbbbb)"},
		{"not checked out", behind, mainRef, "main updated to origin's main (bbbbbbb)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if step, line := decideMain(tc.f); step != tc.step || line != tc.line {
				t.Errorf("decideMain = %v %q, want %v %q", step, line, tc.step, tc.line)
			}
		})
	}
}

// Boundary: git's transport to a bare remote. A session squash-merged on the
// remote: clean brings main up to the remote's and then removes the session.
func TestCleanFollowsTheRemote(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	remote := filepath.Join(t.TempDir(), "remote.git")
	testenv.Git(t, repo, "clone", "-q", "--bare", repo, remote)
	testenv.Git(t, repo, "remote", "add", "origin", remote)
	if _, err := startIn(t, repo, "x", "feature"); err != nil {
		t.Fatal(err)
	}
	wt := WorktreePath(repo, "x")
	testenv.Write(t, filepath.Join(wt, "x.txt"), "x")
	testenv.Git(t, wt, "add", "x.txt")
	testenv.Git(t, wt, "commit", "-q", "-m", "x")
	testenv.Git(t, wt, "push", "-q", "origin", "feature/x")

	other := filepath.Join(t.TempDir(), "other")
	testenv.Git(t, repo, "clone", "-q", remote, other)
	testenv.Git(t, other, "merge", "-q", "--squash", "origin/feature/x")
	testenv.Git(t, other, "commit", "-q", "-m", "x (#1)")
	testenv.Git(t, other, "push", "-q", "origin", "main")

	out, err := cleanIn(repo)
	if err != nil || !strings.Contains(out, "main updated to origin's main (") || !strings.Contains(out, "removed feature/x (merged into main)\n") {
		t.Fatalf("%q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(repo, "x.txt")); err != nil {
		t.Errorf("main's checkout didn't follow: %v", err)
	}
	if out, err := cleanIn(repo); err != nil || out != "nothing to clean: no merged reeve branches\n" {
		t.Errorf("again: %q, %v", out, err)
	}
}

// Boundary: git's transport to a bare remote. The remote merged a newer
// version of a session and deleted its branch: clean keeps this clone's
// older copy and says why.
func TestCleanExplainsAGoneUnmergedSession(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	remote := filepath.Join(t.TempDir(), "remote.git")
	testenv.Git(t, repo, "clone", "-q", "--bare", repo, remote)
	testenv.Git(t, repo, "remote", "add", "origin", remote)
	if _, err := startIn(t, repo, "x", "feature"); err != nil {
		t.Fatal(err)
	}
	wt := WorktreePath(repo, "x")
	testenv.Write(t, filepath.Join(wt, "x.txt"), "x")
	testenv.Git(t, wt, "add", "x.txt")
	testenv.Git(t, wt, "commit", "-q", "-m", "x")
	testenv.Git(t, wt, "push", "-q", "-u", "origin", "feature/x")

	other := filepath.Join(t.TempDir(), "other")
	testenv.Git(t, repo, "clone", "-q", remote, other)
	testenv.Git(t, other, "checkout", "-q", "feature/x")
	testenv.Write(t, filepath.Join(other, "x.txt"), "x, reviewed")
	testenv.Git(t, other, "commit", "-q", "-am", "review")
	testenv.Git(t, other, "checkout", "-q", "main")
	testenv.Git(t, other, "merge", "-q", "--squash", "feature/x")
	testenv.Git(t, other, "commit", "-q", "-m", "x (#1)")
	testenv.Git(t, other, "push", "-q", "origin", "main", ":feature/x")
	testenv.Git(t, repo, "fetch", "-q", "--prune", "origin")

	out, err := cleanIn(repo)
	want := "kept feature/x: its remote branch is gone, but it isn't merged: merging it into main conflicts in x.txt\n" +
		"  if main has its work (its pull request merged a newer version), delete it yourself: git worktree remove " + wt + " && git branch -D feature/x\n"
	if err != nil || !strings.Contains(out, want) {
		t.Fatalf("%q, %v\nwant it to hold %q", out, err, want)
	}
}

// Boundary: the worktrees on disk. Clean run inside a merged session's
// worktree keeps it.
func TestCleanKeepsTheWorktreeItRunsIn(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	mergedSession(t, repo, "here")
	wt := WorktreePath(repo, "here")
	out, err := cleanIn(filepath.Join(wt, ".reeve"))
	if want := "kept chore/here: you are in its worktree " + wt + "; move to " + repo + " and run reeve clean again\n"; err != nil || out != want {
		t.Fatalf("%q, %v\nwant %q", out, err, want)
	}
	if out, err := cleanIn(repo); err != nil || !strings.Contains(out, "removed chore/here") {
		t.Fatalf("from the clone: %q, %v", out, err)
	}
}

// Boundary: git's ref and index locks, with several sessions' reeves syncing
// main at once, checked out (its files move too) or not: each sees main
// follow the remote, none warns.
func TestSyncMainFromSeveralSessionsAtOnce(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	for _, checkedOut := range []bool{true, false} {
		t.Run(fmt.Sprintf("checked out %v", checkedOut), func(t *testing.T) {
			t.Parallel()
			syncAtOnce(t, checkedOut)
		})
	}
}

func syncAtOnce(t *testing.T, checkedOut bool) {
	repo := reeveRepo(t, "app")
	remote := filepath.Join(t.TempDir(), "remote.git")
	testenv.Git(t, repo, "clone", "-q", "--bare", repo, remote)
	testenv.Git(t, repo, "remote", "add", "origin", remote)
	other := filepath.Join(t.TempDir(), "other")
	testenv.Git(t, repo, "clone", "-q", remote, other)
	testenv.Git(t, other, "commit", "-q", "--allow-empty", "-m", "merged elsewhere")
	testenv.Git(t, other, "push", "-q", "origin", "main")
	if !checkedOut {
		testenv.Git(t, repo, "checkout", "-q", "-b", "other")
	}

	const sessions = 6
	lines := make([]string, sessions)
	oks := make([]bool, sessions)
	var wg sync.WaitGroup
	for i := range sessions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lines[i], oks[i] = syncMain(repo)
		}()
	}
	wg.Wait()
	for i := range sessions {
		if !oks[i] || strings.HasPrefix(lines[i], "main stays") {
			t.Errorf("session %d: %q, ok %v", i, lines[i], oks[i])
		}
	}
	if got, want := testenv.Git(t, repo, "rev-parse", "main"), testenv.Git(t, other, "rev-parse", "HEAD"); got != want {
		t.Errorf("main at %s, want %s", got, want)
	}
}
