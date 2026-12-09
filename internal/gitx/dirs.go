package gitx

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/fsx"
)

// Dirs are a worktree's locations, found by reading files only.
type Dirs struct {
	Root   string // top of the worktree (holds .git)
	GitDir string // the worktree's git dir
	Common string // the git dir shared by all worktrees
}

var ErrNoRepo = errors.New("not in a git repository")

// FindDirs finds the worktree the way git does (nearest .git directory or
// "gitdir:" file, then commondir) without running git, for the hook's hot
// path. Paths have symlinks resolved.
func FindDirs(dir string) (*Dirs, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	dir = fsx.Real(dir)
	for {
		dotgit := filepath.Join(dir, ".git")
		if fi, err := os.Stat(dotgit); err == nil {
			return dirsAt(dir, dotgit, fi.IsDir())
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, ErrNoRepo
		}
		dir = parent
	}
}

// dirsAt reads the dirs of the worktree whose .git is dotgit: a folder in a
// main worktree, a "gitdir:" file in a linked one.
func dirsAt(root, dotgit string, isDir bool) (*Dirs, error) {
	d := &Dirs{Root: root, GitDir: dotgit, Common: dotgit}
	if !isDir {
		b, err := os.ReadFile(dotgit)
		if err != nil {
			return nil, err
		}
		if d.GitDir, err = parseGitFile(dotgit, string(b)); err != nil {
			return nil, err
		}
		d.Common = d.GitDir
		if b, err := os.ReadFile(filepath.Join(d.GitDir, "commondir")); err == nil {
			d.Common = relTo(d.GitDir, strings.TrimSpace(string(b)))
		}
	}
	d.GitDir, d.Common = fsx.Real(d.GitDir), fsx.Real(d.Common)
	return d, nil
}

// parseGitFile reads the "gitdir: <path>" line of the .git file at path.
func parseGitFile(path, content string) (string, error) {
	line, _, _ := strings.Cut(content, "\n")
	gd, ok := strings.CutPrefix(strings.TrimSpace(line), "gitdir:")
	if !ok {
		return "", errors.New(path + ": not a gitdir file")
	}
	return relTo(filepath.Dir(path), strings.TrimSpace(gd)), nil
}

// relTo resolves p against base unless it is absolute.
func relTo(base, p string) string {
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	return filepath.Clean(p)
}

// BranchCommit reads a loose ref, else packed-refs, without running git. ok
// is false when that can't be done cheaply and for sure (reftable, a
// symbolic ref, an odd file, no such branch): callers then ask git.
func BranchCommit(common, branch string) (sha string, ok bool) {
	if fsx.Exists(filepath.Join(common, "reftable")) {
		return "", false
	}
	ref := "refs/heads/" + branch
	if b, err := os.ReadFile(filepath.Join(common, filepath.FromSlash(ref))); err == nil {
		s := strings.TrimSpace(string(b))
		return s, isHexSHA(s)
	} else if !os.IsNotExist(err) {
		return "", false
	}
	f, err := os.Open(filepath.Join(common, "packed-refs"))
	if err != nil {
		return "", false
	}
	defer f.Close()
	return packedRef(f, ref)
}

// packedRef finds ref's "<sha> <ref>" line in a packed-refs file.
func packedRef(r io.Reader, ref string) (sha string, ok bool) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		sha, name, found := strings.Cut(sc.Text(), " ")
		if found && name == ref {
			return sha, isHexSHA(sha)
		}
	}
	return "", false
}

func isHexSHA(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
