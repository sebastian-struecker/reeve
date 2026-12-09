package state

import (
	"sort"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
)

var TaskTypes = []string{"feature", "fix", "chore"}

func ValidType(t string) bool {
	for _, v := range TaskTypes {
		if v == t {
			return true
		}
	}
	return false
}

// Session is a branch with a reeve-type.
type Session struct {
	Repo     string // main worktree of the repo
	Branch   string
	Type     string
	Worktree string // "" when the branch has no worktree
	Merged   bool   // merged into main: reeve clean removes it
	Report   string // path of the last done report, if any
	Outcome  string // how the last done ended, if one ran
	// Moved: the branch has commits that last done didn't check.
	Moved bool
}

// ListSessions skips a branch whose reeve-type outlived it.
func ListSessions(dir string) ([]Session, error) {
	repo, err := gitx.MainWorktree(dir)
	if err != nil {
		return nil, err
	}
	types, err := Types(repo)
	if err != nil {
		return nil, err
	}
	if len(types) == 0 {
		return nil, nil
	}
	wts, err := gitx.Worktrees(repo)
	if err != nil {
		return nil, err
	}
	w, err := Open(repo)
	if err != nil {
		return nil, err
	}
	wtOf := worktreeOf(wts)
	var out []Session
	for branch, typ := range types {
		s, ok, err := readSession(repo, w, branch)
		if err != nil {
			return nil, err
		}
		if ok {
			s.Type, s.Worktree = typ, wtOf[branch]
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Branch < out[j].Branch })
	return out, nil
}

// worktreeOf maps each checked-out branch to its worktree.
func worktreeOf(wts []gitx.Worktree) map[string]string {
	out := map[string]string{}
	for _, w := range wts {
		if w.Branch != "" {
			out[w.Branch] = w.Path
		}
	}
	return out
}

// readSession is false for a branch that is gone.
func readSession(repo string, w *WorkDir, branch string) (Session, bool, error) {
	ok, err := gitx.BranchExists(repo, branch)
	if err != nil || !ok {
		return Session{}, false, err
	}
	merged, err := IsMerged(repo, branch)
	if err != nil {
		return Session{}, false, err
	}
	s := Session{Repo: repo, Branch: branch, Merged: merged}
	if fsx.Present(w.Report(branch)) {
		s.Report = w.Report(branch)
	}
	var o Outcome
	if _, err := ReadJSON(w.Outcome(branch), &o); err == nil && o.State != "" {
		s.Outcome = o.State
		tip, _ := gitx.RevParse(repo, gitx.BranchRef(branch))
		s.Moved = o.Head != "" && tip != o.Head
	}
	return s, true, nil
}

// IsMerged needs all of these, and missing evidence means "not merged",
// because reeve clean deletes merged sessions:
//   - main holds the branch: its tip is reachable from main, or it changes
//     files since reeve-base and merging it would change nothing (a squash
//     or rebase merge);
//   - the tip moved off reeve-base, the commit reeve start branched from;
//   - the branch's reflog shows work made on it (a commit, a real merge
//     or a cherry-pick), not only fast-forwards to main's commits.
//
// A fresh session, or an idle one fast-forwarded to main, isn't merged.
func IsMerged(repo, branch string) (bool, error) {
	base, err := GetBase(repo, branch)
	if err != nil || base == "" {
		return false, err
	}
	held, err := mainHolds(repo, branch, base)
	if err != nil || !held {
		return false, err
	}
	tip, err := gitx.RevParse(repo, gitx.BranchRef(branch))
	if err != nil || tip == base {
		return false, err
	}
	subjects, err := gitx.ReflogSubjects(repo, branch)
	if err != nil {
		return false, err
	}
	for _, s := range subjects {
		if ownWork(s) {
			return true, nil
		}
	}
	return false, nil
}

func mainHolds(repo, branch, base string) (bool, error) {
	ref := gitx.BranchRef(branch)
	anc, err := gitx.IsAncestor(repo, ref, gitx.BranchRef(gitx.DefaultBranch))
	if err != nil || anc {
		return anc, err
	}
	// A branch that changes no file would always "change nothing".
	tree, err := gitx.TreeOf(repo, ref)
	if err != nil {
		return false, err
	}
	if baseTree, err := gitx.TreeOf(repo, base); err != nil || tree == baseTree {
		return false, err
	}
	// git before 2.38 has no merge-tree --write-tree: no evidence, so not
	// merged, rather than no session list at all.
	same, err := gitx.ChangesNothing(repo, branch, gitx.DefaultBranch)
	return same && err == nil, nil
}

func ownWork(subject string) bool {
	switch {
	case strings.HasPrefix(subject, "commit"), // commit, commit (amend|merge|initial)
		strings.HasPrefix(subject, "cherry-pick"),
		strings.HasPrefix(subject, "revert"):
		return true
	case strings.HasPrefix(subject, "merge ") && !strings.HasSuffix(subject, ": Fast-forward"):
		return true
	}
	return false
}
