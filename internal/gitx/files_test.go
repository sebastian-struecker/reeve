package gitx

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: diff --name-status and ls-files on commits, the worktree and
// untracked files.
func TestDiffTrackedUntracked(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	testenv.Write(t, filepath.Join(wt, "new.txt"), "n\n")
	testenv.Write(t, filepath.Join(wt, "with space.txt"), "s\n")
	git(t, wt, "add", "new.txt")
	git(t, wt, "commit", "-q", "-m", "add")
	os.Remove(filepath.Join(wt, ".reeve", "config.yaml"))

	commits, err := DiffFiles(wt, "main", "HEAD")
	if err != nil || !slices.Equal(commits, []FileStatus{{'M', ".reeve/config.yaml"}, {'A', "new.txt"}}) {
		t.Fatalf("main..HEAD: %v %v", commits, err)
	}
	worktree, err := DiffFiles(wt, "main")
	if err != nil || !slices.Equal(worktree, []FileStatus{{'D', ".reeve/config.yaml"}, {'A', "new.txt"}}) {
		t.Fatalf("main..worktree: %v %v", worktree, err)
	}
	if got, err := UntrackedFiles(wt); err != nil || !slices.Equal(got, []string{"with space.txt"}) {
		t.Fatalf("untracked: %v %v", got, err)
	}
	all, err := WorktreeChanges(wt, "main")
	if err != nil || !slices.Equal(all, []FileStatus{{'D', ".reeve/config.yaml"}, {'A', "new.txt"}, {'A', "with space.txt"}}) {
		t.Fatalf("worktree changes: %v %v", all, err)
	}
	git(t, wt, "mv", "new.txt", "moved.txt")
	git(t, wt, "commit", "-q", "-m", "move")
	if got, err := DiffFiles(wt, "HEAD~1", "HEAD"); err != nil || !slices.Equal(got, []FileStatus{{'A', "moved.txt"}, {'D', "new.txt"}}) {
		t.Fatalf("a rename is a delete and an add: %v %v", got, err)
	}
	if got, err := DiffFiles(repo, "main", "main"); err != nil || len(got) != 0 {
		t.Fatalf("no diff: %v %v", got, err)
	}
}

// Boundary: ls-files --error-unmatch.
func TestTracked(t *testing.T) {
	testenv.Integration(t)
	repo, _ := scratchRepo(t)
	testenv.Write(t, filepath.Join(repo, "new.txt"), "n\n")
	for path, want := range map[string]bool{".reeve/config.yaml": true, "new.txt": false, "missing": false} {
		if got := Tracked(repo, path); got != want {
			t.Errorf("Tracked(%q) = %v", path, got)
		}
	}
}

func TestParseNameStatus(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, out string
		want      []FileStatus
	}{
		{"status and path alternate", "M\x00a\x00A\x00b c\x00D\x00d\x00", []FileStatus{{'M', "a"}, {'A', "b c"}, {'D', "d"}}},
		{"a status without a path is dropped", "M\x00a\x00A\x00", []FileStatus{{'M', "a"}}},
		{"no output", "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := parseNameStatus([]byte(c.out)); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestSplitNUL(t *testing.T) {
	t.Parallel()
	if got := splitNUL([]byte("a\x00\x00b c\x00")); !slices.Equal(got, []string{"a", "b c"}) {
		t.Errorf("got %q", got)
	}
	if got := splitNUL(nil); got != nil {
		t.Errorf("no output: %q", got)
	}
}

func TestParseDeletions(t *testing.T) {
	t.Parallel()
	out := "D\x00a_test.go\x00R100\x00old_test.go\x00new_test.go\x00R087\x00x_test.go\x00x_spec.txt\x00"
	want := []Deletion{{Path: "a_test.go"}, {Path: "old_test.go", To: "new_test.go"}, {Path: "x_test.go", To: "x_spec.txt"}}
	if got := parseDeletions([]byte(out)); !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
	if got := parseDeletions(nil); len(got) != 0 {
		t.Errorf("none: %v", got)
	}
}

// Boundary: git's rename detection between two commits.
func TestDeletions(t *testing.T) {
	testenv.Integration(t)
	_, wt := scratchRepo(t)
	body := strings.Repeat("a line that stays the same\n", 20)
	testenv.Write(t, filepath.Join(wt, "keep_test.go"), body)
	testenv.Write(t, filepath.Join(wt, "gone_test.go"), "gone\n")
	git(t, wt, "add", ".")
	git(t, wt, "commit", "-q", "-m", "tests")
	base := git(t, wt, "rev-parse", "HEAD")
	git(t, wt, "mv", "keep_test.go", "moved.go")
	git(t, wt, "rm", "-q", "gone_test.go")
	git(t, wt, "commit", "-q", "-m", "move")
	got, err := Deletions(wt, base, "HEAD")
	want := []Deletion{{Path: "gone_test.go"}, {Path: "keep_test.go", To: "moved.go"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v %v", got, err)
	}
}
