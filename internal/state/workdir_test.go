package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestWorkDirFromWorktreeIsMainRepos(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	wt := filepath.Join(t.TempDir(), "wt")
	testenv.Git(t, repo, "worktree", "add", "-q", "-b", "feature/x", wt)

	w, err := Open(wt)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(repo, ".git", "reeve")
	if w.Dir != want {
		t.Fatalf("Dir = %q, want %q", w.Dir, want)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("Open created %s (err %v); it must be lazy", want, err)
	}
}

func TestEnsureCreatesOnlyInsideGit(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	w, err := Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Ensure(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(repo, ".git", "reeve")); err != nil || !fi.IsDir() {
		t.Fatalf(".git/reeve not a dir: %v", err)
	}
	if out := testenv.Git(t, repo, "status", "--porcelain", "--ignored"); out != "" {
		t.Fatalf("working tree changed: %q", out)
	}
}

func TestBranchFilesAreFlat(t *testing.T) {
	t.Parallel()
	w := &WorkDir{Dir: "/r/.git/reeve"}
	for name, got := range map[string]string{
		"report":  w.Report("feature/x"),
		"answers": w.Answers("feature/x"),
		"review":  w.Review("feature/x"),
	} {
		if filepath.Dir(got) != w.Dir {
			t.Errorf("%s: %q is not directly in %q", name, got, w.Dir)
		}
		if !strings.Contains(filepath.Base(got), "feature__x") {
			t.Errorf("%s: %q lacks the sanitised branch", name, got)
		}
	}
	if got := w.InitRecord(); got != "/r/.git/reeve/init.json" {
		t.Errorf("InitRecord = %q", got)
	}
}

func TestSanitizeBranch(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"main":       "main",
		"feature/x":  "feature__x",
		"a/b/c":      "a__b__c",
		"fix/ä":      "fix__%C3%A4",
		"x:y":        "x%3Ay",
		"snake_case": "snake_case",
		"a__b":       "a%5F%5Fb",
		"a_/b":       "a%5F__b",
		"a/_b":       "a__%5Fb",
		"100%":       "100%25",
		"v1.2-rc":    "v1.2-rc",
		"we ird":     "we%20ird",
	}
	for in, want := range cases {
		if got := sanitizeBranch(in); got != want {
			t.Errorf("sanitizeBranch(%q) = %q, want %q", in, got, want)
		}
	}
	// Injective on the tricky cases.
	seen := map[string]string{}
	for _, b := range []string{"a/b", "a__b", "a_b", "a/_b", "a_/b", "a%2Fb"} {
		s := sanitizeBranch(b)
		if prev, ok := seen[s]; ok {
			t.Errorf("%q and %q both map to %q", prev, b, s)
		}
		seen[s] = b
	}
}
