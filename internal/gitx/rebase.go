package gitx

import (
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/fsx"
)

// RebaseError is a rebase that failed. Stopped means it stopped part way and
// was aborted, so the branch is as it was, unless AbortErr is set too.
type RebaseError struct {
	Err       error
	Stopped   bool
	AbortErr  error
	Conflicts []string // the files in conflict when it stopped
}

func (e *RebaseError) Error() string { return e.Err.Error() }
func (e *RebaseError) Unwrap() error { return e.Err }

// Rebase rebases the checked-out branch onto onto. On a failure it aborts,
// so the branch is exactly as it was, and returns a *RebaseError.
func Rebase(dir, onto string) error {
	_, err := run(dir, "rebase", "--quiet", onto)
	if err == nil {
		return nil
	}
	e := &RebaseError{Err: err}
	if !rebaseInProgress(dir) {
		return e
	}
	e.Stopped = true
	out, _ := run(dir, "diff", "--name-only", "--diff-filter=U")
	e.Conflicts = strings.Fields(string(out))
	if _, err := run(dir, "rebase", "--abort"); err != nil {
		e.AbortErr = err
	}
	return e
}

func rebaseInProgress(dir string) bool {
	for _, name := range []string{"rebase-merge", "rebase-apply"} {
		p, err := runLine(dir, "rev-parse", "--path-format=absolute", "--git-path", name)
		if err == nil && fsx.Exists(filepath.Clean(p)) {
			return true
		}
	}
	return false
}
