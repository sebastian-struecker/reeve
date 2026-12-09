package gitx

import "strings"

// FileStatus is A, M or D; renames are split into a delete and an add.
type FileStatus struct {
	Status byte
	Path   string
}

// DiffFiles diffs one rev against the working tree, or two commits.
func DiffFiles(dir string, revs ...string) ([]FileStatus, error) {
	out, err := run(dir, append([]string{"diff", "--name-status", "--no-renames", "-z"}, revs...)...)
	if err != nil {
		return nil, err
	}
	return parseNameStatus(out), nil
}

// parseNameStatus reads `diff --name-status -z` without renames: status and
// path alternate.
func parseNameStatus(out []byte) []FileStatus {
	f := splitNUL(out)
	var files []FileStatus
	for i := 0; i+1 < len(f); i += 2 {
		files = append(files, FileStatus{Status: f[i][0], Path: f[i+1]})
	}
	return files
}

// StagedFiles is the index against base.
func StagedFiles(dir, base string) ([]FileStatus, error) {
	return DiffFiles(dir, "--cached", base)
}

// WorktreeChanges is the diff against base of commits, uncommitted changes
// and untracked files (as added).
func WorktreeChanges(dir, base string) ([]FileStatus, error) {
	files, err := DiffFiles(dir, base)
	if err != nil {
		return nil, err
	}
	untracked, err := UntrackedFiles(dir)
	for _, p := range untracked {
		files = append(files, FileStatus{Status: 'A', Path: p})
	}
	return files, err
}

func Tracked(dir, path string) bool {
	_, err := run(dir, "ls-files", "--error-unmatch", "--", path)
	return err == nil
}

// UntrackedFiles lists the files git neither tracks nor ignores.
func UntrackedFiles(dir string) ([]string, error) {
	out, err := run(dir, "ls-files", "--others", "--exclude-standard", "-z")
	return splitNUL(out), err
}

func splitNUL(out []byte) []string {
	var recs []string
	for _, r := range strings.Split(string(out), "\x00") {
		if r != "" {
			recs = append(recs, r)
		}
	}
	return recs
}

// Deletion is a file `from` has that `to` doesn't; To is its new path when
// git sees a rename.
type Deletion struct {
	Path, To string
}

// Deletions lists the files deleted or renamed from `from` to `to`, with
// git's rename detection (50% similar by default).
func Deletions(dir, from, to string) ([]Deletion, error) {
	out, err := run(dir, "diff", "--name-status", "-M", "-z", "--diff-filter=DR", from, to)
	if err != nil {
		return nil, err
	}
	return parseDeletions(out), nil
}

// parseDeletions reads `diff --name-status -M -z`: a status, then one path,
// or two for a rename (R and its score).
func parseDeletions(out []byte) []Deletion {
	f := splitNUL(out)
	var dels []Deletion
	for i := 0; i < len(f); {
		switch {
		case f[i][0] == 'R' && i+2 < len(f):
			dels = append(dels, Deletion{Path: f[i+1], To: f[i+2]})
			i += 3
		case f[i][0] == 'D' && i+1 < len(f):
			dels = append(dels, Deletion{Path: f[i+1]})
			i += 2
		default:
			return dels
		}
	}
	return dels
}
