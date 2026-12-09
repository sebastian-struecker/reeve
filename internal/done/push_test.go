package done

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestPickRemote(t *testing.T) {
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
			got, ok, err := pickRemote(tc.remotes, tc.branchRemote, tc.set, "feature/x")
			if got != tc.want || ok != tc.ok || (err == nil) != (tc.err == "") || err != nil && err.Error() != tc.err {
				t.Errorf("got %q %v %v", got, ok, err)
			}
		})
	}
}

func TestLeaseDecision(t *testing.T) {
	t.Parallel()
	const sha = "0123456789abcdef"
	moved := "origin's feature/x has commits this branch doesn't account for (0123456); someone else may have pushed there. Fetch and look (git fetch origin; git log origin/feature/x), then sort it out by hand"
	base := leaseFacts{remote: "origin", branch: "feature/x", sha: sha, known: true, preRebase: true}
	broken := errors.New("broken")
	for _, tc := range []struct {
		name   string
		change func(*leaseFacts)
		lease  string
		err    string
	}{
		{"no copy on the remote: a plain push", func(f *leaseFacts) { f.sha = "" }, "", ""},
		{"a fast-forward: a plain push", func(f *leaseFacts) { f.inHead = true }, "", ""},
		{"the tracking ref's copy is leased", func(f *leaseFacts) { f.tracking = sha }, sha, ""},
		{"an ancestor of the tip before the rebase is leased", func(f *leaseFacts) { f.inPreRebase = true }, sha, ""},
		{"a commit not here is someone else's", func(f *leaseFacts) { f.known = false }, "", moved},
		{"a commit outside the branch is someone else's", func(*leaseFacts) {}, "", moved},
		{"without the tip before the rebase it is someone else's", func(f *leaseFacts) { f.preRebase, f.inPreRebase = false, true }, "", moved},
		{"an error reading HEAD's history is returned", func(f *leaseFacts) { f.inHeadErr = broken }, "", "broken"},
		{"an error reading the old tip's history is returned", func(f *leaseFacts) { f.inPreRebaseErr = broken }, "", "broken"},
		{"the tracking ref wins over the error", func(f *leaseFacts) { f.tracking, f.inPreRebaseErr = sha, broken }, sha, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := base
			tc.change(&f)
			lease, err := leaseDecision(f)
			if lease != tc.lease || (err == nil) != (tc.err == "") || err != nil && err.Error() != tc.err {
				t.Errorf("got %q, %v", lease, err)
			}
		})
	}
}

// Boundary: git push to a bare remote, plain and then with a lease after
// the rebase onto a main that moved.
func TestPushToABareRemoteAndAfterARebase(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	bare := filepath.Join(t.TempDir(), "remote.git")
	testenv.Git(t, dir, "init", "-q", "--bare", bare)
	testenv.Git(t, dir, "remote", "add", "origin", bare)
	if code, out, errs := runDone(t, dir); code != ExitOK || !strings.Contains(out, "reeve done: pushed feature/x to origin") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	if remote, head := testenv.Git(t, bare, "rev-parse", "feature/x"), testenv.Git(t, dir, "rev-parse", "HEAD"); remote != head {
		t.Fatalf("remote %s, HEAD %s", remote, head)
	}
	if up := testenv.Git(t, dir, "rev-parse", "--abbrev-ref", "feature/x@{upstream}"); up != "origin/feature/x" {
		t.Errorf("upstream %q", up)
	}
	testenv.Git(t, dir, "checkout", "-q", "main")
	testenv.Write(t, filepath.Join(dir, "m.txt"), "m\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "main moves")
	testenv.Git(t, dir, "checkout", "-q", "feature/x")
	code, out, errs := runDone(t, dir)
	if code != ExitOK || !strings.Contains(out, "to origin, --force-with-lease (the branch was rebased)") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	if remote, head := testenv.Git(t, bare, "rev-parse", "feature/x"), testenv.Git(t, dir, "rev-parse", "HEAD"); remote != head {
		t.Errorf("after the rebase: remote %s, HEAD %s", remote, head)
	}
	if testenv.Git(t, bare, "branch", "--list", "main") != "" {
		t.Error("main was pushed")
	}
}

// Boundary: git ls-remote on a remote that isn't there warns right after the
// rebase; the checks still run and the push fails.
func TestUnreachableRemoteWarnsFirst(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	testenv.Git(t, dir, "remote", "add", "origin", filepath.Join(t.TempDir(), "gone.git"))
	code, out, errs := runDone(t, dir)
	warn, scan := strings.Index(out, "warning remote"), strings.Index(out, "secrets scan")
	if code != ExitFail || warn < 0 || scan < warn || !strings.Contains(out, "failed  push") ||
		!strings.Contains(errs, "git remote get-url origin") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
}

// Boundary: a draft runs every step on a real session but never pushes.
func TestDraftPushesNothing(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	var out, errb bytes.Buffer
	if code := Run(Options{Dir: dir, Stdout: &out, Stderr: &errb, Draft: true}); code != ExitOK || !strings.Contains(out.String(), "reeve done: draft, so nothing was pushed\n") {
		t.Fatalf("exit %d\n%s\n%s", code, out.String(), errb.String())
	}
}

func TestIsRelativePath(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"../remote.git", true},
		{"remote.git", true},
		{"./sub/remote.git", true},
		{"/srv/remote.git", false},
		{"https://example.com/a/b.git", false},
		{"file:///srv/remote.git", false},
		{"git@example.com:a/b.git", false},
		{"./a:b", true},
		{"", false},
	} {
		if got := isRelativePath(tc.url); got != tc.want {
			t.Errorf("isRelativePath(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}

func TestGitReason(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, out, want string }{
		{"ssh's cause, not git's generic line",
			"git ls-remote origin refs/heads/x: git@host: Permission denied (publickey).\nfatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists. (exit status 128)",
			"git@host: Permission denied (publickey)."},
		{"an error: line", "git ls-remote origin refs/heads/x: error: cannot run ssh: No such file or directory\nfatal: unable to fork (exit status 128)",
			"error: cannot run ssh: No such file or directory"},
		{"a one-line fatal: with the exit status", "git ls-remote origin refs/heads/x: fatal: unable to access 'https://h/a.git/': Could not resolve host: h (exit status 128)",
			"fatal: unable to access 'https://h/a.git/': Could not resolve host: h"},
		{"no stderr", "git ls-remote origin refs/heads/x: exit status 128", "exit status 128"},
		{"nothing", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := gitReason(tc.out); got != tc.want {
				t.Errorf("gitReason = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFromClone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, url, root, clone, want string }{
		{"a relative URL in a worktree", "../remote.git", "/w/repo-worktrees/x", "/w/repo", "/w/remote.git"},
		{"in the clone itself it already works", "../remote.git", "/w/repo/", "/w/repo", ""},
		{"an absolute URL", "/srv/remote.git", "/w/repo-worktrees/x", "/w/repo", ""},
		{"an scp-like URL", "git@h:a/b.git", "/w/repo-worktrees/x", "/w/repo", ""},
		{"no clone known", "../remote.git", "/w/repo-worktrees/x", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := fromClone(tc.url, tc.root, tc.clone); got != tc.want {
				t.Errorf("fromClone = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUnreachableMessage(t *testing.T) {
	t.Parallel()
	gitOut := "git ls-remote origin refs/heads/x: git@h: Permission denied (publickey).\nfatal: Could not read from remote repository. (exit status 128)"
	head := "reeve done: can't reach origin; the checks run, the push will fail."
	for _, tc := range []struct{ name, abs, want string }{
		{"a relative URL from a worktree gets the absolute one", "/w/remote.git",
			head + "\n  origin's URL is a relative path, and git reads it from this worktree, not from the clone.\n  Make it absolute: git remote set-url origin /w/remote.git"},
		{"else git's reason", "",
			head + " See its URL with git remote get-url origin\n  git: git@h: Permission denied (publickey)."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := unreachableMessage("origin", tc.abs, gitOut); got != tc.want {
				t.Errorf("got\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}
