package flow

import (
	"fmt"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
)

// Syncing main: reeve clean, reeve start and reeve done fast-forward main to
// the remote's main, so a merge made there is seen here and a session starts
// from it.
// reeve's reference-transaction hook lets an agent make only this move.

// mainFacts are what moving main depends on.
type mainFacts struct {
	remote        string // "" without a remote
	err           error  // no remote picked, or the fetch failed
	local, theirs string // main's sha here and on the remote
	behind        bool   // local is an ancestor of theirs
	ahead         bool   // theirs is an ancestor of local
	checkout      string // the worktree main is checked out in, or ""
	dirty         bool   // that worktree has changes to tracked files
}

type mainStep int

const (
	mainStay     mainStep = iota
	mainCheckout          // fast-forward main and its checkout's files
	mainRef               // move main alone; nothing has it checked out
)

// SyncMain is syncMain for the clone dir is in; reeve done runs it first.
func SyncMain(dir string) (string, bool) {
	repo, err := gitx.MainWorktree(dir)
	if err != nil {
		return "", true
	}
	return syncMain(repo)
}

// MainAtRemote: main is at the remote's main as the last fetch saw it,
// which reeve done's sync just made. Without a remote it isn't.
func MainAtRemote(dir string) bool {
	repo, err := gitx.MainWorktree(dir)
	if err != nil {
		return false
	}
	remote, ok, err := gitx.BranchRemote(repo, gitx.DefaultBranch)
	if !ok || err != nil {
		return false
	}
	theirs, err := gitx.RevParse(repo, gitx.TrackingRef(remote, gitx.DefaultBranch))
	return err == nil && mainAt(repo, theirs)
}

// syncMain moves main up to the remote's main when it may, and returns the
// line to print, or "". ok is false when main stays though the remote's
// main may be ahead of it.
func syncMain(repo string) (line string, ok bool) {
	f := gatherMain(repo)
	step, line := decideMain(f)
	if err := applyMain(repo, f, step); err != nil && !mainAt(repo, f.theirs) {
		return "main stays as it is: " + firstLine(err.Error()), false
	}
	return line, step != mainStay || line == ""
}

// mainAt: main is at sha, as when another session's reeve moved it there
// first and this one's move then failed.
func mainAt(repo, sha string) bool {
	local, err := gitx.RevParse(repo, gitx.BranchRef(gitx.DefaultBranch))
	return err == nil && local == sha
}

func gatherMain(repo string) mainFacts {
	var f mainFacts
	var ok bool
	if f.remote, ok, f.err = gitx.BranchRemote(repo, gitx.DefaultBranch); !ok || f.err != nil {
		return f
	}
	if f.theirs, f.err = gitx.FetchBranch(repo, f.remote, gitx.DefaultBranch); f.err != nil {
		f.err = fmt.Errorf("can't fetch it from %s (%s)", f.remote, firstLine(f.err.Error()))
		return f
	}
	if f.local, f.err = gitx.RevParse(repo, gitx.BranchRef(gitx.DefaultBranch)); f.err != nil {
		return f
	}
	if f.behind, f.err = gitx.IsAncestor(repo, f.local, f.theirs); f.err != nil {
		return f
	}
	if f.ahead, f.err = gitx.IsAncestor(repo, f.theirs, f.local); f.err != nil {
		return f
	}
	f.checkout, f.dirty, f.err = checkoutOfMain(repo)
	return f
}

// checkoutOfMain is the worktree main is checked out in, and whether it has
// changes to tracked files; untracked ones git keeps or refuses to overwrite.
func checkoutOfMain(repo string) (string, bool, error) {
	wts, err := gitx.Worktrees(repo)
	if err != nil {
		return "", false, err
	}
	for _, wt := range wts {
		if wt.Branch != gitx.DefaultBranch {
			continue
		}
		changes, err := gitx.Status(wt.Path, gitx.StatusOpts{})
		if err != nil {
			return "", false, err
		}
		for _, c := range changes {
			if c.Code != "??" && c.Code != "!!" {
				return wt.Path, true, nil
			}
		}
		return wt.Path, false, nil
	}
	return "", false, nil
}

// decideMain: main moves only forward, to the remote's main, and never under
// someone's uncommitted changes.
func decideMain(f mainFacts) (mainStep, string) {
	const stay = "main stays as it is: "
	switch {
	case f.err != nil:
		return mainStay, stay + f.err.Error()
	case f.remote == "", f.local == f.theirs, f.ahead:
		return mainStay, ""
	case !f.behind:
		return mainStay, fmt.Sprintf("%sit and %s's main have each got commits the other hasn't", stay, f.remote)
	case f.dirty:
		return mainStay, fmt.Sprintf("%s%s's main is ahead, but %s has uncommitted changes", stay, f.remote, f.checkout)
	case f.checkout != "":
		return mainCheckout, fmt.Sprintf("main updated to %s's main (%s)", f.remote, short(f.theirs))
	}
	return mainRef, fmt.Sprintf("main updated to %s's main (%s)", f.remote, short(f.theirs))
}

func applyMain(repo string, f mainFacts, step mainStep) error {
	switch step {
	case mainCheckout:
		return gitx.FastForward(f.checkout, f.theirs)
	case mainRef:
		return gitx.MoveBranch(repo, gitx.DefaultBranch, f.theirs, f.local)
	}
	return nil
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}
