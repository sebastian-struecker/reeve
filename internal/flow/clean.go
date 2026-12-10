package flow

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/stacks"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

type CleanOptions struct {
	Dir string
	// Agent and AgentTools as in StartOptions: an agent in a session's
	// worktree is told how its tool leaves it.
	Agent      bool
	AgentTools []string
	Stdout     io.Writer
}

// Clean brings main up to the remote's main, then removes the worktree and
// local branch of every reeve branch merged into main. Dirty worktrees, the
// one it runs in, unmerged branches and .git/reeve/ stay. Ignored build
// output (node_modules/) goes with its worktree.
func Clean(o CleanOptions) error {
	repo, err := gitx.MainWorktree(o.Dir)
	if err != nil {
		return err
	}
	if line, _ := syncMain(repo); line != "" {
		fmt.Fprintln(o.Stdout, line)
	}
	var leave string
	if o.Agent {
		leave = leaveHow(ownTools(provider.All(), o.AgentTools))
	}
	n, _, err := cleanRepo(repo, here{o.Dir, leave}, o.Stdout, true)
	if n == 0 && err == nil {
		fmt.Fprintln(o.Stdout, "nothing to clean: no merged reeve branches")
	}
	return err
}

// cleanRepo returns how many merged sessions it reported (removed or kept)
// and removed. A failing session doesn't stop the rest. The worktree holding
// here stays: removing it pulls the folder from under the shell in it.
// explainGone says why an unmerged session whose remote branch is gone stays.
func cleanRepo(repo string, at here, w io.Writer, explainGone bool) (reported, removed int, err error) {
	sessions, err := state.ListSessions(repo)
	if err != nil {
		return 0, 0, err
	}
	var errs []error
	for _, s := range sessions {
		if !s.Merged {
			if why := goneNotMerged(s); why != "" && explainGone {
				fmt.Fprintf(w, "kept %s: %s\n  %s\n", s.Branch, why, deleteHint(s))
			}
			continue
		}
		reported++
		if reason, err := cleanSession(repo, at, s); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s.Branch, err))
			continue
		} else if reason != "" {
			fmt.Fprintf(w, "kept %s: %s\n", s.Branch, reason)
			continue
		}
		removed++
		fmt.Fprintf(w, "removed %s (merged into %s)\n", s.Branch, gitx.DefaultBranch)
	}
	return reported, removed, errors.Join(errs...)
}

// keepReason says why a worktree must stay, or "": changes, or ignored files
// that git worktree remove would delete (.env, local configs). The settings
// file reeve start copied in counts only when it differs from main's, and
// build output a stack rebuilds (node_modules/) not at all. A folder ignored
// as a whole is one entry, so git doesn't walk node_modules.
func keepReason(repo, wt string) (string, error) {
	list, err := ignoredStatus(wt)
	if err != nil {
		return "", err
	}
	sameLocal := func(path string) bool {
		return slices.Contains(allLocalFiles(), path) && sameContent(filepath.Join(wt, path), filepath.Join(repo, path))
	}
	return keepReasonFrom(wt, list, sameLocal, stacks.IsRebuilt), nil
}

// ignoredStatus lists wt's changes with each ignored folder as one entry,
// except a folder holding a local file: it is listed file by file, so
// keepReasonFrom can compare the settings copy (a repo may ignore .claude/).
func ignoredStatus(wt string) ([]gitx.Change, error) {
	list, err := gitx.Status(wt, gitx.StatusOpts{AllUntracked: true, Ignored: true, IgnoredFolders: true})
	if err != nil {
		return nil, err
	}
	var out []gitx.Change
	for _, c := range list {
		if c.Code != "!!" || !holdsLocalFile(c.Path, allLocalFiles()) {
			out = append(out, c)
			continue
		}
		files, err := gitx.Status(wt, gitx.StatusOpts{AllUntracked: true, Ignored: true}, c.Path)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	return out, nil
}

// holdsLocalFile: path is a folder ("dir/", as git lists one) with one of
// locals inside.
func holdsLocalFile(path string, locals []string) bool {
	return strings.HasSuffix(path, "/") &&
		slices.ContainsFunc(locals, func(f string) bool { return strings.HasPrefix(f, path) })
}

// keepReasonFrom: sameLocal says whether path is a local file the same as
// main's copy; rebuilt whether a stack's tools can make path again.
func keepReasonFrom(wt string, list []gitx.Change, sameLocal, rebuilt func(path string) bool) string {
	var ignored []string
	for _, c := range list {
		if c.Code != "!!" {
			return fmt.Sprintf("its worktree %s has uncommitted changes", wt)
		}
		if !sameLocal(c.Path) && !rebuilt(c.Path) {
			ignored = append(ignored, c.Path)
		}
	}
	if len(ignored) == 0 {
		return ""
	}
	return fmt.Sprintf("its worktree %s has %d ignored %s (%s); move or delete %s, then run reeve clean again",
		wt, len(ignored), textx.Plural(len(ignored), "path", "paths"), shortList(ignored), textx.Plural(len(ignored), "it", "them"))
}

// maxListed paths a kept worktree's reason names before "and N more".
const maxListed = 5

func shortList(paths []string) string {
	if len(paths) <= maxListed {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(paths[:maxListed], ", "), len(paths)-maxListed)
}

func sameContent(a, b string) bool {
	da, errA := os.ReadFile(a)
	db, errB := os.ReadFile(b)
	return errA == nil && errB == nil && bytes.Equal(da, db)
}

// here is where reeve clean runs, and how the agent running it leaves a
// worktree ("" for a human, or a tool that only needs a cd).
type here struct {
	dir, leave string
}

// leaveHow is the tools' one way to leave a worktree, or "" when they have
// none or differ.
func leaveHow(ps []*provider.Provider) string {
	how := ""
	for _, p := range ps {
		switch {
		case p.LeaveWorktree == "":
		case how == "":
			how = p.LeaveWorktree
		case how != p.LeaveWorktree:
			return ""
		}
	}
	return how
}

func inWorktreeReason(wt, repo, leave string) string {
	if leave == "" {
		return fmt.Sprintf("you are in its worktree %s; move to %s and run reeve clean again", wt, repo)
	}
	return fmt.Sprintf("you are in its worktree %s; leave it %s, then run reeve clean again from %s", wt, leave, repo)
}

func cleanSession(repo string, at here, s state.Session) (string, error) {
	if s.Worktree != "" {
		if within(at.dir, s.Worktree) {
			return inWorktreeReason(s.Worktree, repo, at.leave), nil
		}
		if reason, err := cleanWorktree(repo, s.Worktree); err != nil || reason != "" {
			return reason, err
		}
	}
	// WhyNotMerged checked the branch against main, so -D is safe; -d would
	// compare with HEAD, which may be another branch.
	if err := gitx.DeleteBranch(repo, s.Branch); err != nil {
		return "", err
	}
	return "", state.UnsetType(repo, s.Branch)
}

// cleanWorktree removes a session's worktree, or returns why it stays.
func cleanWorktree(repo, wt string) (string, error) {
	if filepath.Clean(wt) == filepath.Clean(repo) {
		return fmt.Sprintf("it is checked out in the main worktree %s", repo), nil
	}
	if !fsx.Present(wt) { // already gone: only git's record is left
		return "", gitx.ForgetWorktree(repo, wt)
	}
	if reason, err := keepReason(repo, wt); err != nil || reason != "" {
		return reason, err
	}
	if err := gitx.RemoveWorktree(repo, wt, false); err != nil {
		return "", err
	}
	removeWorktreesFolder(repo, wt)
	return "", nil
}

// removeWorktreesFolder removes reeve's ../<repo>-worktrees, if wt was in it
// and it is now empty.
func removeWorktreesFolder(repo, wt string) {
	if parent := filepath.Dir(wt); parent == filepath.Dir(WorktreePath(repo, "x")) {
		os.Remove(parent)
	}
}

// within: path is dir or inside it, links resolved.
func within(path, dir string) bool {
	if path == "" {
		return false
	}
	p, err1 := filepath.EvalSymlinks(path)
	d, err2 := filepath.EvalSymlinks(dir)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(d, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
