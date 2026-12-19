package state

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// One reeve done at a time on a branch: two would rebase the same worktree
// and write the same review, answers and report. The lock is an flock on a
// file in .git/reeve/: the kernel gives it back when its reeve ends, killed
// or not, so a lock is never stale. The file stays; it holds the last
// holder's pid, only for the message.

// ErrDoneRunning: another reeve done holds the branch's lock.
var ErrDoneRunning = errors.New("another reeve done runs on this branch")

func (w *WorkDir) DoneLock(branch string) string { return w.branchFile("done", branch, ".lock") }

// LockDone takes the branch's lock for this process; release gives it back.
func (w *WorkDir) LockDone(branch string) (release func(), err error) {
	if err := w.Ensure(); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(w.DoneLock(branch), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		b, _ := io.ReadAll(f)
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w (%s%s): wait for it to end, then run reeve done again", ErrDoneRunning, branch, holder(string(b)))
		}
		return nil, fmt.Errorf("lock %s: %w", f.Name(), err)
	}
	// Only the message reads the pid, so a failed write costs nothing else.
	if f.Truncate(0) == nil {
		f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	}
	return func() { f.Close() }, nil
}

// holder names the lock's pid from the file's content, or nothing when it
// holds none (the holder may not have written it yet).
func holder(content string) string {
	pid, err := strconv.Atoi(strings.TrimSpace(content))
	if err != nil || pid <= 0 {
		return ""
	}
	return ", pid " + strconv.Itoa(pid)
}
