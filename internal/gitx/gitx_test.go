package gitx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

var git = testenv.Git

// scratchRepo makes a repo with .reeve/config.yaml committed on main, and a
// linked worktree on branch "feature" whose copy differs.
func scratchRepo(t *testing.T) (repo, wt string) {
	t.Helper()
	repo = testenv.Repo(t, map[string]string{".reeve/config.yaml": "# reeve settings\n"})
	wt = filepath.Join(realpath(t, t.TempDir()), "wt")
	git(t, repo, "worktree", "add", "-q", "-b", "feature", wt)
	testenv.Write(t, filepath.Join(wt, ".reeve", "config.yaml"), "# reeve settings\nlevel: strict\n")
	git(t, wt, "commit", "-q", "-am", "branch edit")
	return repo, wt
}

func realpath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Boundary: git cat-file and rev-parse exit codes, read as absent or not.
func TestShowFile(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	main := BranchRef(DefaultBranch)
	for _, c := range []struct {
		name, dir, ref, path string
		want                 string
		is                   error // nil: no error; errPlain: an error that isn't ErrNotExist or ErrNoRef
	}{
		{"main from a linked worktree", wt, DefaultBranch, ".reeve/config.yaml", "# reeve settings\n", nil},
		{"paths are from the root in a subfolder", filepath.Join(repo, ".reeve"), "main", ".reeve/config.yaml", "# reeve settings\n", nil},
		{"a missing path", repo, "main", ".reeve/missing.yaml", "", ErrNotExist},
		{"a missing path from a subfolder", filepath.Join(repo, ".reeve"), main, ".reeve/nope.yaml", "", ErrNotExist},
		{"a missing ref", repo, BranchRef("nope"), ".reeve/config.yaml", "", ErrNoRef},
		{"a folder is not absent", repo, main, ".reeve", "", errPlain},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := ShowFile(c.dir, c.ref, c.path)
			switch c.is {
			case nil:
				if err != nil || string(got) != c.want {
					t.Fatalf("got %q, %v", got, err)
				}
			case errPlain:
				if err == nil || errors.Is(err, ErrNotExist) || errors.Is(err, ErrNoRef) {
					t.Fatalf("want a plain error, got %v", err)
				}
			default:
				if !errors.Is(err, c.is) || (c.is == ErrNoRef && errors.Is(err, ErrNotExist)) {
					t.Fatalf("want %v, got %v", c.is, err)
				}
			}
		})
	}
}

var errPlain = errors.New("plain")

// Boundary: git resolves a short name to a tag before a branch.
func TestBranchRefIgnoresTagWithSameName(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	git(t, repo, "tag", DefaultBranch, "feature")
	got, err := ShowFile(wt, BranchRef(DefaultBranch), ".reeve/config.yaml")
	if err != nil || string(got) != "# reeve settings\n" {
		t.Fatalf("want the main branch's file, got %q, %v", got, err)
	}
}

// Boundary: git's replace refs, which would make main show another file.
func TestShowFileIgnoresReplaceRefs(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	blob := git(t, repo, "rev-parse", "main:.reeve/config.yaml")
	testenv.Write(t, filepath.Join(repo, "loose.yaml"), "level: strict\n")
	git(t, repo, "replace", blob, git(t, repo, "hash-object", "-w", "loose.yaml"))
	got, err := ShowFile(repo, BranchRef("main"), ".reeve/config.yaml")
	if err != nil || string(got) != "# reeve settings\n" {
		t.Fatalf("want main's own file, got %q, %v", got, err)
	}
}

// Boundary: an object missing from git's store must not read as absent.
func TestShowFileBrokenObjectIsAPlainError(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	blob := git(t, repo, "rev-parse", "main:.reeve/config.yaml")
	if err := os.Remove(filepath.Join(repo, ".git", "objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	_, err := ShowFile(repo, BranchRef("main"), ".reeve/config.yaml")
	if err == nil || errors.Is(err, ErrNotExist) || errors.Is(err, ErrNoRef) {
		t.Fatalf("object-store errors must not look absent; got %v", err)
	}
}

// Boundary: git honours GIT_DIR and friends over the folder it runs in.
func TestCallerGitEnvIsIgnored(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	other := testenv.Repo(t, nil)
	// As inside a git hook of another repo:
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(other, ".git", "index"))
	t.Setenv("GIT_COMMON_DIR", filepath.Join(other, ".git"))
	got, err := ShowFile(repo, BranchRef("main"), ".reeve/config.yaml")
	if err != nil || string(got) != "# reeve settings\n" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// Boundary: git's stderr outside a repo.
func TestGitStderrSurfacesInErrors(t *testing.T) {
	testenv.Integration(t)
	_, err := RepoRoot(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "not a git repository") {
		t.Fatalf("want git's stderr in error, got %v", err)
	}
}

// Boundary: rev-parse and symbolic-ref in a main and a linked worktree.
func TestRepoRootCommonDirCurrentBranch(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	if root, err := RepoRoot(wt); err != nil || realpath(t, root) != wt {
		t.Fatalf("RepoRoot = %q, %v", root, err)
	}
	if common, err := CommonDir(wt); err != nil || realpath(t, common) != filepath.Join(repo, ".git") {
		t.Fatalf("CommonDir = %q, %v", common, err)
	}
	if br, err := CurrentBranch(wt); err != nil || br != "feature" {
		t.Fatalf("CurrentBranch = %q, %v", br, err)
	}
	if br, err := CurrentBranch(repo); err != nil || br != "main" {
		t.Fatalf("CurrentBranch = %q, %v", br, err)
	}
	if m, err := MainWorktree(wt); err != nil || realpath(t, m) != repo {
		t.Fatalf("MainWorktree = %q, %v", m, err)
	}
}

// Boundary: symbolic-ref's message for a detached HEAD.
func TestCurrentBranchErrDetachedOnlyWhenDetached(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	git(t, repo, "checkout", "-q", "--detach")
	_, err := CurrentBranch(repo)
	if !errors.Is(err, ErrDetached) || !strings.Contains(err.Error(), "not a symbolic ref") {
		t.Fatalf("detached: %v", err)
	}
	_, err = CurrentBranch(filepath.Join(t.TempDir(), "gone"))
	if err == nil || errors.Is(err, ErrDetached) {
		t.Fatalf("another failure: %v", err)
	}
}

// Boundary: rev-parse, ancestry and reflog on real history.
func TestRefsAndAncestry(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	feature := git(t, repo, "rev-parse", "feature")
	if got, err := RevParse(repo, "feature"); err != nil || got != feature {
		t.Fatalf("RevParse = %q, %v", got, err)
	}
	if _, err := RevParse(repo, "nope"); err == nil {
		t.Fatal("RevParse of a missing ref")
	}
	if got, err := TreeOf(repo, "feature"); err != nil || got != git(t, repo, "rev-parse", "feature^{tree}") {
		t.Fatalf("TreeOf = %q, %v", got, err)
	}
	if got, err := TreesSince(repo, "main", "feature"); err != nil || len(got) == 0 || got[0] != git(t, repo, "rev-parse", "feature^{tree}") {
		t.Fatalf("TreesSince(main, feature) = %q, %v", got, err)
	}
	if got, err := TreesSince(repo, "feature", "main"); err != nil || len(got) != 0 {
		t.Fatalf("TreesSince(feature, main) = %q, %v", got, err)
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"main", "feature", true}, {"feature", "main", false}, {"main", "main", true}} {
		if got, err := IsAncestor(repo, c.a, c.b); err != nil || got != c.want {
			t.Errorf("IsAncestor(%s, %s) = %v, %v", c.a, c.b, got, err)
		}
	}
	if ok, err := BranchExists(repo, "feature"); err != nil || !ok {
		t.Fatalf("BranchExists = %v, %v", ok, err)
	}
	if s, err := ReflogSubjects(wt, "feature"); err != nil || len(s) != 2 || s[0] != "commit: branch edit" {
		t.Fatalf("ReflogSubjects = %q, %v", s, err)
	}
	if s, err := ReflogSubjects(repo, "absent"); err != nil || s != nil {
		t.Fatalf("no reflog: %q, %v", s, err)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
