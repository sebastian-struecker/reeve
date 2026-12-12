package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/sebastian-struecker/reeve/internal/gitx"
)

// Temporary folders are named prefix<pid>-… after the reeve that made them.
// reeve installs no signal handler, so a killed reeve leaves them behind and the
// next reeve removes those whose pid no longer runs.

func PidPattern(prefix string) string { return fmt.Sprintf("%s%d-", prefix, os.Getpid()) }

// DeadPid reports whether name is prefix<pid>-… and that pid no longer runs.
func DeadPid(name, prefix string) bool {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return false
	}
	num, _, _ := strings.Cut(rest, "-")
	pid, err := strconv.Atoi(num)
	if err != nil || pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == syscall.ESRCH
}

func RemoveDead(dir, prefix string) {
	paths, err := filepath.Glob(filepath.Join(dir, prefix+"*"))
	if err != nil {
		return
	}
	for _, p := range paths {
		if DeadPid(filepath.Base(p), prefix) {
			os.RemoveAll(p)
		}
	}
}

// RemoveDeadWorktrees removes the temporary worktrees, and their folders,
// that a killed reeve left under prefix<pid>-… (there is no signal
// handler), then prunes git's worktree list.
func RemoveDeadWorktrees(root, prefix string) {
	if list, err := gitx.Worktrees(root); err == nil {
		for _, w := range list {
			parent := filepath.Dir(w.Path)
			if DeadPid(filepath.Base(parent), prefix) {
				gitx.RemoveWorktree(root, w.Path, true)
				os.RemoveAll(parent)
			}
		}
	}
	RemoveDead(os.TempDir(), prefix)
	gitx.PruneWorktrees(root)
}
