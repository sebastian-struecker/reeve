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
// no check, so it works from any clone of the repo, at any time.
func Approve(o ApproveOptions) (int, error) {
	w, branch, err := approveTarget(o)
	if err != nil {
		return ExitFail, err
	}
	p, err := loadPending(w, branch)
	if err != nil {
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

// approveTarget is the repo's working dir and the branch to approve for.
func approveTarget(o ApproveOptions) (*state.WorkDir, string, error) {
	root, err := gitx.RepoRoot(o.Dir)
	if err != nil {
		return nil, "", err
	}
	branch := o.Branch
	if branch == "" {
		if branch, err = gitx.CurrentBranch(root); err != nil {
			return nil, "", err
		}
	}
	if branch == "" || branch == gitx.DefaultBranch {
		return nil, "", fmt.Errorf("name the session branch: reeve approve <branch>")
	}
	w, err := state.Open(root)
	return w, branch, err
}

// withApprovals adds the items to what was approved before.
func withApprovals(approved []approval, items []item, when string) []approval {
	out := append([]approval(nil), approved...)
	for _, it := range items {
		out = append(out, approval{Key: it.Key, Shown: it.Shown, When: when})
	}
	return out
}
