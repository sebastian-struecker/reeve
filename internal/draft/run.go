package draft

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// treePrefix is followed by the pid of the reeve that made the folder.
const treePrefix = "reeve-commands-"

// outputLines is how much of a failed line's output the answer keeps.
const outputLines = 40

// shell runs line in dir; the real one is runx.ShellEnv. signaled: the line
// was killed, or reeve got a signal (Ctrl-C) while it ran; a timeout is
// ErrTimeout, not signaled, so the run goes on.
type shell func(dir, line string, timeout time.Duration, out io.Writer) (code int, signaled bool, err error)

func realShell(dir, line string, timeout time.Duration, out io.Writer) (int, bool, error) {
	return runx.ShellEnv(dir, line, nil, timeout, runx.Streams{Stdout: out, Stderr: out})
}

// runOrder is setup first, so the checks find their dependencies, then
// reeve done's order.
var runOrder = []string{config.SetupSlot, "lint", "test", "audit"}

// runLines runs each line once in a temporary worktree of HEAD, which is
// what reeve done checks. A signal stops the run.
func runLines(root string, c config.Commands, o Options) (Result, error) {
	state.RemoveDeadWorktrees(root, treePrefix)
	tree, cleanup, err := gitx.TempWorktree(root, state.PidPattern(treePrefix), "tree", "HEAD")
	defer cleanup()
	if err != nil {
		return Result{}, fmt.Errorf("a worktree to run the lines in: %w", err)
	}
	missing := missingDirs(tree, c) // before any line can make or remove one
	r := Result{OK: true, Problems: []string{}, Lines: []Verdict{}}
	for _, sl := range runOrder {
		for _, l := range c.Of(sl) {
			out := outcome{missingDir: missing[l.Dir]}
			if !out.missingDir {
				if o.Progress != nil {
					fmt.Fprintf(o.Progress, "reeve commands: running %s (%s)\n", sl, l)
				}
				out = runOne(tree, l, o)
			}
			r.Lines = append(r.Lines, verdictAfterRun(Verdict{Slot: sl, Dir: l.Dir, Run: l.Run}, out))
			r.OK = r.OK && r.Lines[len(r.Lines)-1].Status == StatusOK
			if out.signaled {
				return r, nil
			}
		}
	}
	return r, nil
}

// missingDirs are the lines' folders that the fresh worktree lacks.
func missingDirs(tree string, c config.Commands) map[string]bool {
	out := map[string]bool{}
	for _, sl := range runOrder {
		for _, l := range c.Of(sl) {
			if !fsx.IsDir(filepath.Join(tree, filepath.FromSlash(l.Dir))) {
				out[l.Dir] = true
			}
		}
	}
	return out
}

// runOne runs l and notes whether it changed the tree.
func runOne(tree string, l config.Line, o Options) outcome {
	before, beforeErr := treeState(tree)
	var buf bytes.Buffer
	sh := o.Shell
	if sh == nil {
		sh = realShell
	}
	code, signaled, err := sh(filepath.Join(tree, filepath.FromSlash(l.Dir)), l.Run, o.Timeout, &buf)
	after, afterErr := treeState(tree)
	return outcome{
		code: code, signaled: signaled, err: err, timedOut: errors.Is(err, runx.ErrTimeout),
		output: tail(buf.String(), outputLines),
		// A state reeve can't read counts as changed: a lint line must be
		// seen to leave the tree alone.
		dirtied: beforeErr != nil || afterErr != nil || after != before,
	}
}

// treeState is what differs from HEAD, each file with its content's hash, so
// a second change to a file the setup already changed shows.
func treeState(tree string) (string, error) {
	changes, err := gitx.Status(tree, gitx.StatusOpts{AllUntracked: true})
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, c := range changes {
		fmt.Fprintf(h, "%s\x00", c)
		if data, err := os.ReadFile(filepath.Join(tree, filepath.FromSlash(c.Path))); err == nil {
			h.Write(data)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// tail is s's last n lines.
func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
