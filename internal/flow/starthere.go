package flow

import (
	"errors"
	"fmt"
	"path/filepath"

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
	startFacts
	branch    string
	branchErr error  // HEAD is detached, or git failed
	typ       string // the branch's reeve-type, when it is a session already
	typErr    error
}

func gatherHere(dir string) (hereFacts, error) {
	f := hereFacts{}
	l, err := config.Load(dir)
	if err != nil {
		f.loadErr = err
		return f, nil
	}
	f.providers = l.Providers
	f.setup = l.Commands.Of(config.SetupSlot)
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
// main, or records nothing.
func adoptSession(f hereFacts, typ string) (err error) {
	base, err := gitx.MergeBase(f.repo, gitx.BranchRef(f.branch), gitx.BranchRef(gitx.DefaultBranch))
	if err != nil {
		return fmt.Errorf("%s and %s share no commit: %w", f.branch, gitx.DefaultBranch, err)
	}
	defer func() {
		if err != nil {
			state.UnsetType(f.repo, f.branch)
		}
	}()
	if err := copyMissingSettings(f.repo, f.wt); err != nil {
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

// copyMissingSettings copies in the providers' local files the worktree
// lacks; the tool that made it may have written its own.
func copyMissingSettings(repo, wt string) error {
	for _, f := range allLocalFiles() {
		if fsx.Present(filepath.Join(wt, f)) {
			continue
		}
		if err := copyLocalFile(repo, wt, f); err != nil {
			return err
		}
	}
	return nil
}

// StartHere is reeve start --here: the session is the branch checked out in
// dir, in the worktree it is already in.
func StartHere(o StartOptions) error {
	if err := typeRefusal(o.Type); err != nil {
		return err
	}
	synced, refreshed, refreshErr := prepareMain(o.Dir)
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
	r := gatherStartReport(f.startFacts, f.branch, o.Type)
	r.synced, r.here, r.setup = synced, true, len(f.setup) > 0
	r.hooksRefreshed, r.refreshErr = len(refreshed) > 0, refreshErr
	fmt.Fprint(o.Stdout, startReport(r))
	return nil
}
