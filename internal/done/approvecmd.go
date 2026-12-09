package done

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

type ApproveOptions struct {
	Dir    string
	Branch string // "" is the current branch
	Stdin  io.Reader
	Stdout io.Writer
	TTY    bool // a human at a terminal; reeve approve asks nothing else
	Now    func() time.Time
}

// ErrNoTerminal: only a human at a terminal approves.
var ErrNoTerminal = errors.New("reeve approve asks the human on a terminal; an agent can't approve")

// Approve is reeve approve: it shows what the last reeve done left waiting
// for the branch, asks one y/N, and keeps the yes for reeve done. It runs
// no check, so it works at any time, from the main checkout or any of its
// worktrees (they share .git/reeve/).
func Approve(o ApproveOptions) (int, error) {
	t, err := approveTarget(o)
	if err != nil {
		return ExitFail, err
	}
	w, branch := t.work, t.branch
	p, err := loadPending(w, branch)
	if err != nil {
		return ExitFail, err
	}
	if err := stalePending(p, t.tip, branch); err != nil {
		return ExitFail, err
	}
	approved, err := loadApprovals(w, branch)
	if err != nil {
		return ExitFail, err
	}
	waiting := unapproved(p.Items, approved)
	if len(waiting) == 0 {
		fmt.Fprintf(o.Stdout, "Nothing on %s waits for your approval.\n", branch)
		return ExitOK, nil
	}
	if !o.TTY {
		return ExitFail, ErrNoTerminal
	}
	fmt.Fprintf(o.Stdout, "What reeve done left waiting on %s at %s:\n", branch, short(p.Head))
	fmt.Fprint(o.Stdout, view(waiting))
	prompt := fmt.Sprintf("\nApprove %s on %s? [y/N] ", parts(waiting), branch)
	if !runx.Yes(runx.Ask(bufio.NewReader(o.Stdin), o.Stdout, prompt)) {
		fmt.Fprintln(o.Stdout, "Not approved; nothing was kept.")
		return ExitFail, nil
	}
	if err := saveApprovals(w, branch, withApprovals(approved, waiting, o.Now().Format("2006-01-02 15:04"))); err != nil {
		return ExitFail, err
	}
	fmt.Fprintf(o.Stdout, "Approved %d %s. The next reeve done on %s pushes if all else passes.\n",
		len(waiting), textx.Plural(len(waiting), "item", "items"), branch)
	return ExitOK, nil
}

// target is the branch to approve for, its tip and the repo's working dir.
type target struct {
	work   *state.WorkDir
	branch string
	tip    string
}

func approveTarget(o ApproveOptions) (target, error) {
	root, err := gitx.RepoRoot(o.Dir)
	if err != nil {
		return target{}, err
	}
	t := target{branch: o.Branch}
	if t.branch == "" {
		if t.branch, err = gitx.CurrentBranch(root); err != nil {
			return target{}, err
		}
	}
	if t.branch == "" || t.branch == gitx.DefaultBranch {
		return target{}, fmt.Errorf("name the session branch: reeve approve <branch>")
	}
	if t.tip, err = gitx.RevParse(root, gitx.BranchRef(t.branch)); err != nil {
		return target{}, fmt.Errorf("no branch %s", t.branch)
	}
	t.work, err = state.Open(root)
	return t, err
}

// stalePending: what waits was found on the commit the last reeve done
// checked; after another commit the human would approve content they don't
// see on the branch.
func stalePending(p pendingFile, tip, branch string) error {
	if len(p.Items) == 0 || p.Head == tip {
		return nil
	}
	return fmt.Errorf("the last reeve done on %s checked %s, but the branch is at %s now; run reeve done there again (the agent does), then reeve approve",
		branch, short(p.Head), short(tip))
}

// withApprovals adds the items to what was approved before.
func withApprovals(approved []approval, items []item, when string) []approval {
	out := append([]approval(nil), approved...)
	for _, it := range items {
		out = append(out, approval{Key: it.Key, Shown: it.Shown, When: when})
	}
	return out
}
