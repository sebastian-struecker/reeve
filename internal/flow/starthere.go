package flow

import (
	"errors"
	"fmt"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// reeve start --here makes the branch of a worktree that another tool made
// (an agent tool's own worktrees, an app running several agents) a session,
// so reeve done finishes it as it does one that reeve start made.

// hereFacts are what reeve start --here checks before it changes anything.
type hereFacts struct {
	loadErr   error
	providers []string
	repo      string // the main worktree
	wt        string // the worktree dir is in
	branch    string
	branchErr error  // HEAD is detached, or git failed
	typ       string // the branch's reeve-type, when it is a session already
	typErr    error
}

// gatherHere stops at a config that doesn't load: nothing else matters then.
func gatherHere(dir string) (hereFacts, error) {
	var f hereFacts
	l, err := config.Load(dir)
	if err != nil {
		f.loadErr = err
		return f, nil
	}
	f.providers = l.Providers
	if f.repo, err = gitx.MainWorktree(dir); err != nil {
		return f, err
	}
	if f.wt, err = gitx.RepoRoot(dir); err != nil {
		return f, err
	}
	if f.branch, f.branchErr = gitx.CurrentBranch(f.wt); f.branchErr == nil {
		f.typ, f.typErr = state.GetType(f.repo, f.branch)
	}
	return f, nil
}

func hereRefusal(f hereFacts) error {
	switch {
	case f.loadErr != nil:
		return loadRefusal(f.loadErr)
	case errors.Is(f.branchErr, gitx.ErrDetached):
		return errors.New("HEAD is detached; reeve start --here makes the branch checked out here a session")
	case f.branchErr != nil:
		return f.branchErr
	case f.typErr != nil:
		return f.typErr
	case f.branch == gitx.DefaultBranch:
		return fmt.Errorf("you are on %s; reeve start --here runs on the branch of a worktree, not on %s", f.branch, f.branch)
	case fsx.Real(f.wt) == fsx.Real(f.repo):
		return fmt.Errorf("%s is the clone itself; reeve start --here runs in a worktree of it. For a session here, reeve start <slug> --type T makes one", f.wt)
	case f.typ != "":
		return fmt.Errorf("branch %s is a reeve session already (type %s)", f.branch, f.typ)
	}
	return nil
}

// adoptSession records the branch as a session that started where it left
// main; on a failure it leaves no reeve keys.
func adoptSession(f hereFacts, typ string) (err error) {
	base, err := gitx.MergeBase(f.repo, gitx.BranchRef(f.branch), gitx.BranchRef(gitx.DefaultBranch))
	if errors.Is(err, gitx.ErrNoMergeBase) {
		return fmt.Errorf("%s and %s share no commit, so it can't be a session that started from %s", f.branch, gitx.DefaultBranch, gitx.DefaultBranch)
	}
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			state.UnsetType(f.repo, f.branch)
		}
	}()
	if err := copySettings(f.repo, f.wt); err != nil {
		return err
	}
	if err := state.SetType(f.repo, f.branch, typ); err != nil {
		return err
	}
	if err := state.SetBase(f.repo, f.branch, base); err != nil {
		return err
	}
	return clearEarlierSession(f.repo, f.branch)
}

// StartHere is reeve start --here: the session is the branch checked out in
// dir, in the worktree it is already in.
func StartHere(o StartOptions) error {
	if err := typeRefusal(o.Type); err != nil {
		return err
	}
	prep := prepareMain(o.Dir)
	f, err := gatherHere(o.Dir)
	if err != nil {
		return err
	}
	if err := hereRefusal(f); err != nil {
		return err
	}
	if err := adoptSession(f, o.Type); err != nil {
		return err
	}
	r := gatherStartReport(f.repo, f.wt, f.providers, f.branch, o.Type, prep)
	r.here = true
	fmt.Fprint(o.Stdout, startReport(r))
	return nil
}
