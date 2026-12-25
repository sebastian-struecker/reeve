package gitx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Worktree struct {
	Path   string
	Head   string
	Branch string // short name; "" when detached or bare
}

// Worktrees lists the repo's worktrees; the first is the main worktree.
func Worktrees(dir string) ([]Worktree, error) {
	out, err := run(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	return parseWorktrees(out), nil
}

func parseWorktrees(out []byte) []Worktree {
	var list []Worktree
	var cur *Worktree
	for _, line := range strings.Split(string(out), "\n") {
		key, val, _ := strings.Cut(line, " ")
		switch key {
		case "worktree":
			list = append(list, Worktree{Path: val})
			cur = &list[len(list)-1]
		case "HEAD":
			if cur != nil {
				cur.Head = val
			}
		case "branch":
			if cur != nil {
				cur.Branch = strings.TrimPrefix(val, "refs/heads/")
			}
		}
	}
	return list
}

func MainWorktree(dir string) (string, error) {
	list, err := Worktrees(dir)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return RepoRoot(dir)
	}
	return list[0].Path, nil
}

func BranchExists(dir, branch string) (bool, error) {
	_, err := run(dir, "rev-parse", "--verify", "--quiet", BranchRef(branch)+"^{commit}")
	return yes(err)
}

// IsAncestor counts a equal to b as an ancestor.
func IsAncestor(dir, a, b string) (bool, error) {
	_, err := run(dir, "merge-base", "--is-ancestor", a, b)
	return yes(err)
}

// ErrNoMergeBase: the two commits share no history.
var ErrNoMergeBase = errors.New("no common commit")

// MergeBase is the commit where a and b last met.
func MergeBase(dir, a, b string) (string, error) {
	sha, err := runLine(dir, "merge-base", a, b)
	if exitCode(err) == 1 {
		return "", ErrNoMergeBase
	}
	return sha, err
}

func RevParse(dir, ref string) (string, error) {
	return runLine(dir, "rev-parse", "--verify", ref+"^{commit}")
}

// EntryID is the id of what ref has at path, a file, folder or submodule;
// "" where it has nothing.
func EntryID(dir, ref, path string) string {
	id, err := runLine(dir, "rev-parse", "--verify", "--quiet", ref+":"+path)
	if err != nil {
		return ""
	}
	return id
}

// TreeOf is the tree ref's commit holds.
func TreeOf(dir, ref string) (string, error) {
	return runLine(dir, "rev-parse", "--verify", ref+"^{tree}")
}

// TreesSince lists the trees of the commits in from..to, newest first.
func TreesSince(dir, from, to string) ([]string, error) {
	out, err := run(dir, "log", "--format=%T", from+".."+to, "--")
	if err != nil {
		return nil, err
	}
	return nonEmptyLines(out), nil
}

// ReflogSubjects returns subjects ("commit: msg", "merge main:
// Fast-forward", …), newest first; a branch without a reflog gives none.
func ReflogSubjects(dir, branch string) ([]string, error) {
	if !reflogExists(dir, branch) {
		return nil, nil
	}
	out, err := run(dir, "reflog", "show", "--format=%gs", BranchRef(branch), "--")
	if err != nil {
		return nil, err
	}
	return nonEmptyLines(out), nil
}

func nonEmptyLines(out []byte) []string {
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

func reflogExists(dir, branch string) bool {
	_, err := run(dir, "reflog", "exists", BranchRef(branch))
	return err == nil
}

// AddWorktree makes branch at base, not tracking anything, checked out in
// a new worktree at path.
func AddWorktree(dir, path, branch, base string) error {
	_, err := run(dir, "worktree", "add", "--quiet", "--no-track", "-b", branch, path, base)
	return err
}

// RemoveWorktree refuses a worktree with changes unless force is set.
func RemoveWorktree(dir, path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	_, err := run(dir, append(args, path)...)
	return err
}

// ForgetWorktree drops git's record of a worktree whose folder is gone,
// locked or not; prune skips a locked one. Never call it on a folder that
// exists: -f -f deletes it whatever it holds.
func ForgetWorktree(dir, path string) error {
	_, err := run(dir, "worktree", "remove", "--force", "--force", path)
	return err
}

// PruneWorktrees drops git's records of worktrees whose folder is gone.
func PruneWorktrees(dir string) error {
	_, err := run(dir, "worktree", "prune")
	return err
}

// TempWorktree checks rev out, detached and without running hooks, in
// <a new temporary folder named by pattern>/<name>. cleanup removes both and
// is safe to call on an error.
func TempWorktree(dir, pattern, name, rev string) (path string, cleanup func(), err error) {
	tmp, err := os.MkdirTemp("", pattern)
	if err != nil {
		return "", func() {}, err
	}
	path = filepath.Join(tmp, name)
	cleanup = func() {
		err := RemoveWorktree(dir, path, true)
		os.RemoveAll(tmp)
		if err != nil { // never added, or half added: drop a stale entry
			PruneWorktrees(dir)
		}
	}
	if _, err := run(dir, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--quiet", "--detach", path, rev); err != nil {
		return "", cleanup, err
	}
	return path, cleanup, nil
}
