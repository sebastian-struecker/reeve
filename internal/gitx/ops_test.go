package gitx

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: status --porcelain with its options and pathspecs.
func TestStatus(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	if got, err := Status(repo, StatusOpts{AllUntracked: true}); err != nil || len(got) != 0 {
		t.Fatalf("Status = %v, %v on a clean tree", got, err)
	}
	testenv.Write(t, filepath.Join(repo, ".gitignore"), "*.log\ndeps/\n")
	testenv.Write(t, filepath.Join(repo, "new", "a.txt"), "a")
	testenv.Write(t, filepath.Join(repo, "x.log"), "x")
	testenv.Write(t, filepath.Join(repo, "deps", "lib", "b.js"), "b")
	testenv.Write(t, filepath.Join(repo, ".reeve", "config.yaml"), "level: strict\n")

	got, err := Status(repo, StatusOpts{})
	if want := []Change{{" M", ".reeve/config.yaml"}, {"??", ".gitignore"}, {"??", "new/"}}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("Status = %v, %v, want %v", got, err, want)
	}
	got, _ = Status(repo, StatusOpts{AllUntracked: true, Ignored: true})
	if !slices.Contains(got, Change{"??", "new/a.txt"}) || !slices.Contains(got, Change{"!!", "x.log"}) {
		t.Fatalf("all untracked and ignored: %v", got)
	}
	if !slices.Contains(got, Change{"!!", "deps/lib/b.js"}) {
		t.Fatalf("all ignored files: %v", got)
	}
	got, _ = Status(repo, StatusOpts{AllUntracked: true, Ignored: true, IgnoredFolders: true})
	if !slices.Contains(got, Change{"!!", "deps/"}) || !slices.Contains(got, Change{"!!", "x.log"}) || slices.Contains(got, Change{"!!", "deps/lib/b.js"}) {
		t.Fatalf("ignored folders as one entry: %v", got)
	}
	got, _ = Status(repo, StatusOpts{}, ".reeve")
	if len(got) != 1 || got[0].String() != " M .reeve/config.yaml" {
		t.Fatalf("limited to .reeve: %v", got)
	}
}

// Boundary: cat-file -e and merge-tree --write-tree.
func TestHasObjectAndMergeTree(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	sha := git(t, repo, "rev-parse", "main:.reeve/config.yaml")
	if !HasObject(repo, "main^{commit}") || HasObject(repo, strings.Repeat("0", len(sha))+"^{commit}") {
		t.Fatal("HasObject")
	}
	merged, err := MergeTree(repo, "main", "main", "feature")
	if err != nil || merged != git(t, wt, "rev-parse", "feature^{tree}") {
		t.Fatalf("MergeTree = %q, %v", merged, err)
	}
}

// Boundary: diff and log on real history.
func TestHistory(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	if d, err := Diff(repo, "main", "feature"); err != nil || !strings.Contains(string(d), "+level: strict") {
		t.Fatalf("Diff = %s, %v", d, err)
	}
	d, err := TextDiff(repo, "main", "feature", 0, ".reeve/config.yaml")
	if err != nil || !strings.Contains(string(d), "@@ -1,0 +2 @@") {
		t.Fatalf("TextDiff -U0 = %s, %v", d, err)
	}
	if m, err := Messages(repo, "main", "feature"); err != nil || strings.TrimSpace(m) != "branch edit" {
		t.Fatalf("Messages = %q, %v", m, err)
	}
}

// Boundary: .gitattributes can't make git hide a file's text from TextDiff.
func TestTextDiffIgnoresAttributes(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, map[string]string{".gitattributes": "*.txt -diff\n", "a.txt": "one\n"})
	testenv.Write(t, filepath.Join(repo, "a.txt"), "one\nme@example.com\n")
	git(t, repo, "commit", "-q", "-am", "email")
	if d, _ := Diff(repo, "HEAD~1", "HEAD"); !strings.Contains(string(d), "Binary files") {
		t.Fatalf("the attribute didn't apply to a plain diff: %s", d)
	}
	d, err := TextDiff(repo, "HEAD~1", "HEAD", -1, "a.txt")
	if err != nil || !strings.Contains(string(d), "+me@example.com") {
		t.Fatalf("TextDiff = %s, %v", d, err)
	}
}

// Boundary: worktree add, remove and prune, and branch -D.
func TestWorktreesAndBranches(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	if !ValidBranchName(repo, "feature/ok") || ValidBranchName(repo, "bad..name") {
		t.Fatal("ValidBranchName")
	}
	wt := filepath.Join(t.TempDir(), "s")
	if err := AddWorktree(repo, wt, "fix/s", "main"); err != nil {
		t.Fatal(err)
	}
	if b, _ := CurrentBranch(wt); b != "fix/s" {
		t.Fatalf("branch %q", b)
	}
	testenv.Write(t, filepath.Join(wt, "dirty"), "x")
	if err := RemoveWorktree(repo, wt, false); err == nil {
		t.Fatal("removed a worktree with changes without force")
	}
	if err := RemoveWorktree(repo, wt, true); err != nil {
		t.Fatal(err)
	}
	if err := DeleteBranch(repo, "fix/s"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := BranchExists(repo, "fix/s"); ok {
		t.Fatal("branch still there")
	}

	gone := filepath.Join(t.TempDir(), "gone")
	if err := AddWorktree(repo, gone, "fix/gone", "main"); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(gone)
	if err := PruneWorktrees(repo); err != nil {
		t.Fatal(err)
	}
	for _, w := range must(Worktrees(repo)) {
		if w.Branch == "fix/gone" {
			t.Fatal("prune kept a worktree whose folder is gone")
		}
	}
}

// Boundary: a detached worktree add that runs no hooks, and its cleanup.
func TestTempWorktree(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	hook := filepath.Join(repo, ".git", "hooks", "post-checkout")
	testenv.Write(t, hook, "#!/bin/sh\ntouch \"$PWD/hook-ran\"\n")
	os.Chmod(hook, 0o755)
	path, cleanup, err := TempWorktree(repo, "reeve-test-*", "tree", "feature")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(path, ".reeve", "config.yaml")); !strings.Contains(string(b), "strict") {
		t.Fatalf("not at feature: %q", b)
	}
	if _, err := os.Stat(filepath.Join(path, "hook-ran")); err == nil {
		t.Fatal("the checkout ran a hook")
	}
	cleanup()
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary folder left: %v", err)
	}
	if n := len(must(Worktrees(repo))); n != 2 {
		t.Fatalf("%d worktrees after cleanup, want 2", n)
	}
}

// Boundary: rebase, its conflict state and --abort.
func TestRebase(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	testenv.Write(t, filepath.Join(repo, "other"), "x")
	git(t, repo, "add", "other")
	git(t, repo, "commit", "-q", "-m", "main moves")
	if err := Rebase(wt, BranchRef("main")); err != nil {
		t.Fatal(err)
	}
	testenv.Write(t, filepath.Join(repo, ".reeve", "config.yaml"), "level: standard\n")
	git(t, repo, "commit", "-q", "-am", "clash")
	before := git(t, wt, "rev-parse", "HEAD")
	err := Rebase(wt, BranchRef("main"))
	var re *RebaseError
	if !errors.As(err, &re) || !re.Stopped || re.AbortErr != nil || !slices.Equal(re.Conflicts, []string{".reeve/config.yaml"}) {
		t.Fatalf("Rebase = %#v", err)
	}
	if after := git(t, wt, "rev-parse", "HEAD"); after != before {
		t.Fatal("the branch moved")
	}
	err = Rebase(wt, "nope")
	if !errors.As(err, &re) || re.Stopped {
		t.Fatalf("a rebase that never started: %#v", err)
	}
}

// Boundary: push to a bare remote through a pre-push hook, with a lease.
func TestPush(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	if r, err := Remotes(repo); err != nil || len(r) != 0 {
		t.Fatalf("Remotes = %v, %v", r, err)
	}
	bare := filepath.Join(t.TempDir(), "origin.git")
	git(t, repo, "init", "-q", "--bare", bare)
	git(t, repo, "remote", "add", "origin", bare)
	if r, _ := Remotes(repo); !slices.Equal(r, []string{"origin"}) {
		t.Fatalf("Remotes = %v", r)
	}
	if sha, err := RemoteBranch(wt, "origin", "feature"); err != nil || sha != "" {
		t.Fatalf("RemoteBranch before = %q, %v", sha, err)
	}
	// reeve's pre-push hook lets through only a push marked with DonePushEnv.
	testenv.Write(t, filepath.Join(repo, ".git", "hooks", "pre-push"), "#!/bin/sh\n[ \""+"$"+DonePushEnv+"\" = 1 ]\n")
	os.Chmod(filepath.Join(repo, ".git", "hooks", "pre-push"), 0o755)
	if err := PushBranch(wt, "origin", "feature", ""); err != nil {
		t.Fatal(err)
	}
	head := git(t, wt, "rev-parse", "HEAD")
	if sha, _ := RemoteBranch(wt, "origin", "feature"); sha != head {
		t.Fatalf("remote at %q, want %q", sha, head)
	}
	git(t, wt, "commit", "-q", "--amend", "-m", "rewritten")
	// A real commit, just not the remote's: the lease is stale.
	stale := git(t, repo, "rev-parse", "main")
	err := PushBranch(wt, "origin", "feature", stale)
	if err == nil || !strings.Contains(err.Error(), "stale info") {
		t.Fatalf("pushed over a stale lease: %v", err)
	}
	if err := PushBranch(wt, "origin", "feature", head); err != nil {
		t.Fatal(err)
	}
	if up := git(t, wt, "rev-parse", "--abbrev-ref", "feature@{upstream}"); up != "origin/feature" {
		t.Fatalf("upstream %q", up)
	}
}

// Boundary: git config --local and its exit codes for absent keys.
func TestLocalConfig(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	if _, ok, err := ConfigGet(repo, "reeve.a"); ok || err != nil {
		t.Fatalf("unset: %v, %v", ok, err)
	}
	must(0, ConfigSet(repo, "reeve.a", "one"))
	must(0, ConfigSet(repo, "branch.feature/x.reeve-type", "fix"))
	if v, ok, err := ConfigGet(repo, "reeve.a"); v != "one" || !ok || err != nil {
		t.Fatalf("set: %q, %v, %v", v, ok, err)
	}
	if m, err := ConfigGetRegexp(repo, `^branch\..*\.reeve-type$`); err != nil || !reflect.DeepEqual(m, map[string]string{"branch.feature/x.reeve-type": "fix"}) {
		t.Fatalf("regexp: %v, %v", m, err)
	}
	if m, err := ConfigGetRegexp(repo, `^none\.`); err != nil || len(m) != 0 {
		t.Fatalf("no match: %v, %v", m, err)
	}
	must(0, ConfigUnset(repo, "reeve.a"))
	must(0, ConfigUnset(repo, "reeve.a"))
	must(0, RemoveSectionIfEmpty(repo, "branch.feature/x"))
	if _, ok, _ := ConfigGet(repo, "branch.feature/x.reeve-type"); !ok {
		t.Fatal("removed a section that holds a key")
	}
	must(0, ConfigUnset(repo, "branch.feature/x.reeve-type"))
	must(0, RemoveSectionIfEmpty(repo, "branch.feature/x"))
	must(0, RemoveSectionIfEmpty(repo, "branch.feature/x"))
	if b, _ := os.ReadFile(filepath.Join(repo, ".git", "config")); strings.Contains(string(b), "feature/x") || strings.Contains(string(b), "[reeve]") {
		t.Fatalf("left behind:\n%s", b)
	}
}

// Boundary: git config at every level, and --show-scope.
func TestConfigLookupReadsEveryLevel(t *testing.T) {
	testenv.Integration(t)
	global := filepath.Join(t.TempDir(), "gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	repo, _ := scratchRepo(t)
	if _, ok, err := ConfigLookup(repo, "core.hooksPath"); ok || err != nil {
		t.Fatalf("unset: %v, %v", ok, err)
	}
	testenv.Write(t, global, "[core]\n\thooksPath = /x\n[alias]\n\tci = commit\n")
	if v, ok, err := ConfigLookup(repo, "core.hooksPath"); v != "/x" || !ok || err != nil {
		t.Fatalf("global: %q, %v, %v", v, ok, err)
	}
	if _, ok, _ := ConfigGet(repo, "core.hooksPath"); ok {
		t.Fatal("ConfigGet reads only the local config")
	}
	if s, err := ConfigScope(repo, "core.hooksPath"); s != "global" || err != nil {
		t.Fatalf("scope: %q, %v", s, err)
	}
	must(0, ConfigSet(repo, "core.hooksPath", "/y"))
	if s, _ := ConfigScope(repo, "core.hooksPath"); s != "local" {
		t.Fatalf("local scope: %q", s)
	}
	if s, err := ConfigScope(repo, "reeve.none"); s != "" || err != nil {
		t.Fatalf("unset scope: %q, %v", s, err)
	}
}

// Boundary: git remote get-url, with insteadOf and from a worktree.
func TestRemoteURL(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	testenv.Git(t, repo, "remote", "add", "origin", "short:a/b.git")
	testenv.Git(t, repo, "config", "url.https://example.com/.insteadOf", "short:")
	for _, dir := range []string{repo, wt} {
		if got, err := RemoteURL(dir, "origin"); err != nil || got != "https://example.com/a/b.git" {
			t.Errorf("RemoteURL(%s) = %q, %v", dir, got, err)
		}
	}
	if _, err := RemoteURL(repo, "gone"); err == nil {
		t.Error("RemoteURL of a missing remote: no error")
	}
}
