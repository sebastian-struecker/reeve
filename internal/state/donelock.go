package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// One reeve done at a time on a branch: two would rebase the same worktree
// and write the same review, answers and report. The lock is a file holding
// the pid of the reeve done that made it; one whose pid no longer runs (a
// killed reeve) is taken over.

// ErrDoneRunning: another reeve done holds the branch's lock.
var ErrDoneRunning = errors.New("another reeve done runs on this branch")

func (w *WorkDir) DoneLock(branch string) string { return w.branchFile("done", branch, ".lock") }

// LockDone takes the branch's lock for this process; release gives it back.
func (w *WorkDir) LockDone(branch string) (release func(), err error) {
	path := w.DoneLock(branch)
	if err := w.Ensure(); err != nil {
		return nil, err
	}
	for range 2 {
		err := linkLock(path, os.Getpid())
		if err == nil {
			return func() { os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		b, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if pid, held := lockHolder(string(b), pidRunning); held {
			return nil, fmt.Errorf("%w (%s, pid %d): wait for it to end, then run reeve done again; if no reeve runs, remove %s", ErrDoneRunning, branch, pid, path)
		}
		os.Remove(path) // its reeve is gone
	}
	return nil, fmt.Errorf("%w (%s): %s keeps coming back", ErrDoneRunning, branch, path)
}

// linkLock makes path hold pid, or fails with os.ErrExist: a hard link of a
// whole file, so no reader sees it half written.
func linkLock(path string, pid int) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "done-lock-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.WriteString(strconv.Itoa(pid) + "\n")
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	return os.Link(tmp.Name(), path)
}

// lockHolder reads a lock file's pid: held while that pid runs. A file that
// names no pid holds nothing.
func lockHolder(content string, running func(int) bool) (pid int, held bool) {
	pid, err := strconv.Atoi(strings.TrimSpace(content))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, running(pid)
}

func pidRunning(pid int) bool { return syscall.Kill(pid, 0) != syscall.ESRCH }
