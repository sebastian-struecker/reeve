package gitx

import (
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestChooseRemote(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		remotes      []string
		branchRemote string
		set          bool
		want         string
		ok           bool
		err          string
	}{
		{name: "no remote stays local"},
		{name: "the branch's remote first", remotes: []string{"origin", "fork"}, branchRemote: "fork", set: true, want: "fork", ok: true},
		{name: "a branch remote that is gone falls back to origin", remotes: []string{"origin"}, branchRemote: "gone", set: true, want: "origin", ok: true},
		{name: "origin", remotes: []string{"fork", "origin"}, want: "origin", ok: true},
		{name: "the only remote", remotes: []string{"up"}, want: "up", ok: true},
		{name: "several and none picked is an error", remotes: []string{"a", "b"},
			err: "the repo has several remotes (a, b) and none is origin; choose one: git config branch.feature/x.remote <remote>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok, err := ChooseRemote(tc.remotes, tc.branchRemote, tc.set, "feature/x")
			if got != tc.want || ok != tc.ok || (err == nil) != (tc.err == "") || err != nil && err.Error() != tc.err {
				t.Errorf("got %q %v %v", got, ok, err)
			}
		})
	}
}

// Boundary: git fetch, merge --ff-only, update-ref and merge-tree against a
// bare remote.
func TestFetchAndFastForward(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, repo, "clone", "-q", "--bare", repo, remote)
	git(t, repo, "remote", "add", "origin", remote)
	other := filepath.Join(t.TempDir(), "other")
	git(t, repo, "clone", "-q", remote, other)
	git(t, other, "commit", "-q", "--allow-empty", "-m", "merged elsewhere")
	git(t, other, "push", "-q", "origin", "main")

	if r, ok, err := BranchRemote(repo, "main"); r != "origin" || !ok || err != nil {
		t.Fatalf("BranchRemote = %q %v %v", r, ok, err)
	}
	sha, err := FetchBranch(repo, "origin", "main")
	if want := git(t, other, "rev-parse", "HEAD"); err != nil || sha != want {
		t.Fatalf("FetchBranch = %q, %v, want %s", sha, err, want)
	}
	old := git(t, repo, "rev-parse", "main")
	if err := MoveBranch(repo, "main", sha, "0123456789012345678901234567890123456789"); err == nil {
		t.Fatal("MoveBranch moved main from a value it no longer has")
	}
	if err := FastForward(repo, sha); err != nil {
		t.Fatal(err)
	}
	if err := MoveBranch(repo, "main", old, sha); err != nil {
		t.Fatal(err)
	}
	if got := git(t, repo, "rev-parse", "main"); got != old {
		t.Fatalf("main at %s after MoveBranch, want %s", got, old)
	}
}

// Boundary: git merge-tree. A squashed branch changes nothing on main; an
// unmerged one changes its files, and one main changed since conflicts.
func TestTryMerge(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	check := func(name string, want MergeCheck) {
		t.Helper()
		got, err := TryMerge(repo, "feature", "main")
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: TryMerge = %+v, %v; want %+v", name, got, err, want)
		}
	}
	check("unmerged", MergeCheck{Files: []string{".reeve/config.yaml"}})
	git(t, repo, "merge", "-q", "--squash", "feature")
	git(t, repo, "commit", "-q", "-m", "squashed")
	check("squashed", MergeCheck{Same: true})
	testenv.Write(t, filepath.Join(wt, "more.txt"), "more")
	git(t, wt, "add", "more.txt")
	git(t, wt, "commit", "-q", "-m", "more")
	check("more work after the squash", MergeCheck{Files: []string{"more.txt"}})
	testenv.Write(t, filepath.Join(repo, ".reeve", "config.yaml"), "# reeve settings\nlevel: relaxed\n")
	git(t, repo, "commit", "-q", "-am", "main changes the same line")
	git(t, wt, "reset", "-q", "--hard", "HEAD~1")
	check("conflict", MergeCheck{Conflict: true, Files: []string{".reeve/config.yaml"}})
}

// Boundary: git merge-tree and the user's diff config. A branch that only
// moves a gitlink changes main even when diff.ignoreSubmodules hides it.
func TestTryMergeIgnoredSubmodule(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	first, second := git(t, repo, "rev-parse", "main"), git(t, wt, "rev-parse", "HEAD")
	git(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+first+",sub")
	git(t, repo, "commit", "-q", "-m", "add sub")
	git(t, wt, "reset", "-q", "--hard", "main")
	git(t, wt, "update-index", "--cacheinfo", "160000,"+second+",sub")
	git(t, wt, "commit", "-q", "-m", "bump sub")
	git(t, repo, "config", "diff.ignoreSubmodules", "all")
	if m, err := TryMerge(repo, "feature", "main"); err != nil || m.Same {
		t.Fatalf("TryMerge = %+v, %v; want a change", m, err)
	}
}

func TestParseMergeTree(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, out string
		tree      string
		conflicts []string
	}{
		{"empty", "", "", nil},
		{"clean", "abc\x00", "abc", nil},
		{"conflicts", "abc\x00a b.txt\x00c\x00", "abc", []string{"a b.txt", "c"}},
	} {
		tree, conflicts := parseMergeTree([]byte(tc.out))
		if tree != tc.tree || !slices.Equal(conflicts, tc.conflicts) {
			t.Errorf("%s: %q %q", tc.name, tree, conflicts)
		}
	}
}

func TestParseUpstreamTrack(t *testing.T) {
	t.Parallel()
	out := []byte("refs/heads/x\x00[gone]\nrefs/heads/x/y\x00[ahead 1]\n")
	if got := parseUpstreamTrack(out, "refs/heads/x"); got != "[gone]" {
		t.Errorf("x: %q", got)
	}
	if got := parseUpstreamTrack(out, "refs/heads/x/y"); got != "[ahead 1]" {
		t.Errorf("x/y: %q", got)
	}
	if got := parseUpstreamTrack(out, "refs/heads/z"); got != "" {
		t.Errorf("z: %q", got)
	}
}

// Boundary: git's upstream tracking against a bare remote. The remote
// branch deleted and pruned is gone; a branch tracking nothing isn't.
func TestUpstreamGone(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, repo, "clone", "-q", "--bare", repo, remote)
	git(t, repo, "remote", "add", "origin", remote)
	gone := func(name string, want bool) {
		t.Helper()
		if got, err := UpstreamGone(repo, "feature"); err != nil || got != want {
			t.Fatalf("%s: UpstreamGone = %v, %v", name, got, err)
		}
	}
	gone("tracking nothing", false)
	git(t, wt, "push", "-q", "-u", "origin", "feature")
	gone("pushed", false)
	git(t, remote, "branch", "-q", "-D", "feature") // merged and deleted there
	gone("deleted there, not fetched", false)
	git(t, repo, "fetch", "-q", "--prune", "origin")
	gone("deleted and pruned", true)
}
