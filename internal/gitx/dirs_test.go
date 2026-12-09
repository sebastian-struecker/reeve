package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: the layout git itself writes for main and linked worktrees.
func TestFindDirsMatchesGit(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	sub := filepath.Join(wt, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{repo, wt, sub} {
		d, err := FindDirs(dir)
		if err != nil {
			t.Fatal(err)
		}
		root, _ := RepoRoot(dir)
		common, _ := CommonDir(dir)
		gitDir := git(t, dir, "rev-parse", "--path-format=absolute", "--git-dir")
		if d.Root != realpath(t, root) || d.Common != realpath(t, common) || d.GitDir != realpath(t, gitDir) {
			t.Errorf("%s: got %+v, git says root %s common %s gitdir %s", dir, d, root, common, gitDir)
		}
	}
}

func TestFindDirs(t *testing.T) {
	t.Parallel()
	base := realpath(t, t.TempDir())
	main, wt := filepath.Join(base, "main"), filepath.Join(base, "wt")
	common := filepath.Join(main, ".git")
	wtGit := filepath.Join(common, "worktrees", "wt")
	testenv.Write(t, filepath.Join(wtGit, "commondir"), "../..\n")
	testenv.Write(t, filepath.Join(wt, ".git"), "gitdir: "+wtGit+"\n")
	testenv.Write(t, filepath.Join(base, "bad", ".git"), "nonsense\n")
	if err := os.MkdirAll(filepath.Join(wt, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, dir string
		want      Dirs
		err       string
	}{
		{"a main worktree", main, Dirs{main, common, common}, ""},
		{"a linked worktree", wt, Dirs{wt, wtGit, common}, ""},
		{"a subfolder finds its worktree", filepath.Join(wt, "a", "b"), Dirs{wt, wtGit, common}, ""},
		{"a .git file that isn't a gitdir file", filepath.Join(base, "bad"), Dirs{}, "not a gitdir file"},
		{"outside a repo", base, Dirs{}, ErrNoRepo.Error()},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d, err := FindDirs(c.dir)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("got %+v, %v; want an error with %q", d, err, c.err)
				}
				return
			}
			if err != nil || *d != c.want {
				t.Errorf("got %+v, %v; want %+v", d, err, c.want)
			}
		})
	}
}

func TestParseGitFile(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, content, want, err string
	}{
		{"an absolute gitdir", "gitdir: /r/.git/worktrees/wt\n", "/r/.git/worktrees/wt", ""},
		{"a relative gitdir is from the file's folder", "gitdir: ../.git/worktrees/wt", "/r/.git/worktrees/wt", ""},
		{"spaces around", "  gitdir:   /x/./y  \nmore\n", "/x/y", ""},
		{"no gitdir line", "nonsense\n", "", "/r/wt/.git: not a gitdir file"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseGitFile("/r/wt/.git", c.content)
			if got != c.want || (err == nil) != (c.err == "") || (err != nil && err.Error() != c.err) {
				t.Errorf("got %q, %v; want %q, %q", got, err, c.want, c.err)
			}
		})
	}
}

const (
	sha1 = "0123456789abcdef0123456789abcdef01234567"
	sha2 = "89abcdef0123456789abcdef0123456789abcdef"
)

func TestPackedRef(t *testing.T) {
	t.Parallel()
	packed := "# pack-refs with: peeled fully-peeled sorted\n" +
		sha1 + " refs/heads/main\n^" + sha2 + "\n" +
		"xyz refs/heads/odd\n" +
		sha2 + " refs/heads/main-2\n"
	for _, c := range []struct {
		name, ref, sha string
		ok             bool
	}{
		{"a packed branch", "refs/heads/main", sha1, true},
		{"the name matches whole", "refs/heads/mai", "", false},
		{"no such branch", "refs/heads/absent", "", false},
		{"a line that isn't a sha", "refs/heads/odd", "xyz", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			sha, ok := packedRef(strings.NewReader(packed), c.ref)
			if sha != c.sha || ok != c.ok {
				t.Errorf("got %q %v, want %q %v", sha, ok, c.sha, c.ok)
			}
		})
	}
}

func TestBranchCommit(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		files map[string]string
		sha   string
		ok    bool
	}{
		{"a loose ref", map[string]string{"refs/heads/main": sha1 + "\n"}, sha1, true},
		{"a packed ref", map[string]string{"packed-refs": sha2 + " refs/heads/main\n"}, sha2, true},
		{"loose wins over packed", map[string]string{"refs/heads/main": sha1, "packed-refs": sha2 + " refs/heads/main\n"}, sha1, true},
		{"a symbolic ref is left to git", map[string]string{"refs/heads/main": "ref: refs/heads/other\n"}, "ref: refs/heads/other", false},
		{"reftable is left to git", map[string]string{"reftable/tables.list": "", "refs/heads/main": sha1}, "", false},
		{"no such branch", map[string]string{"refs/heads/other": sha1}, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			common := t.TempDir()
			for p, s := range c.files {
				testenv.Write(t, filepath.Join(common, p), s)
			}
			sha, ok := BranchCommit(common, "main")
			if sha != c.sha || ok != c.ok {
				t.Errorf("got %q %v, want %q %v", sha, ok, c.sha, c.ok)
			}
		})
	}
}

// Boundary: the loose and packed refs git writes.
func TestBranchCommitLooseAndPacked(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	common := filepath.Join(repo, ".git")
	want := git(t, repo, "rev-parse", "refs/heads/main")
	if got, ok := BranchCommit(common, "main"); !ok || got != want {
		t.Fatalf("loose: %q %v, want %q", got, ok, want)
	}
	git(t, repo, "pack-refs", "--all")
	if _, err := os.Stat(filepath.Join(common, "refs", "heads", "main")); !os.IsNotExist(err) {
		t.Fatalf("main still loose: %v", err)
	}
	if got, ok := BranchCommit(common, "main"); !ok || got != want {
		t.Fatalf("packed: %q %v, want %q", got, ok, want)
	}
}

func TestIsHexSHA(t *testing.T) {
	t.Parallel()
	for s, want := range map[string]bool{
		sha1:                  true,
		sha1 + sha1[:24]:      true, // SHA-256
		sha1[:39]:             false,
		strings.ToUpper(sha1): false,
		"g" + sha1[1:]:        false,
		"":                    false,
	} {
		if got := isHexSHA(s); got != want {
			t.Errorf("isHexSHA(%q) = %v", s, got)
		}
	}
}
