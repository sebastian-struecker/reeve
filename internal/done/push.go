package done

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
)

func (r *run) pushRemote() (remote string, ok bool, err error) {
	remotes, err := gitx.Remotes(r.root)
	if err != nil || len(remotes) == 0 {
		return "", false, err
	}
	b, set, err := gitx.ConfigGet(r.root, "branch."+r.branch+".remote")
	if err != nil {
		return "", false, err
	}
	return pickRemote(remotes, b, set, r.branch)
}

// remoteReachable asks the push remote for the branch before the checks run,
// so the human hears in a second, not after the review, that the push will
// fail. It only warns: offline, or in a sandbox without the remote's host,
// the checks are still worth running. Several remotes and none picked fails.
func (r *run) remoteReachable() bool {
	remote, ok, err := r.pushRemote()
	if err != nil {
		r.record(Step{Name: "remote", Status: Failed, Note: err.Error()})
		fmt.Fprintf(r.o.Stderr, "reeve done: %v\n", err)
		return false
	}
	if !ok {
		return true
	}
	s := r.step("remote", func(s *Step) {
		s.Note = remote + " answers"
		if _, err := gitx.RemoteBranch(r.root, remote, r.branch); err != nil {
			s.Status, s.Note, s.Output = Warning, "can't reach "+remote+"; the push will fail", err.Error()
		}
	})
	if s.Status == Warning {
		fmt.Fprintln(r.o.Stderr, unreachableMessage(remote, r.absoluteURL(remote), s.Output))
	}
	return true
}

// absoluteURL is the absolute path for remote's URL when it is a relative path
// that fails only because this is a session worktree: from the clone, the path
// exists. Else "".
func (r *run) absoluteURL(remote string) string {
	url, err := gitx.RemoteURL(r.root, remote)
	if err != nil {
		return ""
	}
	clone, err := gitx.MainWorktree(r.root)
	if err != nil {
		return ""
	}
	abs := fromClone(url, r.root, clone)
	if abs == "" {
		return ""
	}
	if _, err := os.Stat(abs); err != nil {
		return ""
	}
	return abs
}

// fromClone is a relative url resolved from the clone, when git runs it from
// a worktree beside the clone; else "".
func fromClone(url, root, clone string) string {
	if !isRelativePath(url) || clone == "" || filepath.Clean(root) == filepath.Clean(clone) {
		return ""
	}
	return filepath.Join(clone, url)
}

// unreachableMessage is the warning for a push remote that didn't answer: the
// fix when it is a relative URL read from a worktree (abs), else git's reason
// in one line.
func unreachableMessage(remote, abs, gitOutput string) string {
	head := "reeve done: can't reach " + remote + "; the checks run, the push will fail."
	if abs != "" {
		return fmt.Sprintf("%s\n  %s's URL is a relative path, and git reads it from this worktree, not from the clone.\n  Make it absolute: git remote set-url %s %s", head, remote, remote, abs)
	}
	msg := head + " See its URL with git remote get-url " + remote
	if reason := gitReason(gitOutput); reason != "" {
		msg += "\n  git: " + reason
	}
	return msg
}

// isRelativePath is a local path that isn't absolute: not a URL (scheme://)
// and not scp-like (host:path, a colon before any slash), as git tells them apart.
func isRelativePath(url string) bool {
	if url == "" || filepath.IsAbs(url) || strings.Contains(url, "://") {
		return false
	}
	colon := strings.Index(url, ":")
	return colon < 0 || (strings.Contains(url, "/") && strings.Index(url, "/") < colon)
}

// gitReason is the first line of git's message, without gitx's "git <args>: "
// prefix and exit status. Git writes the specific cause first (ssh's
// "Permission denied (publickey)."), then a generic fatal: line.
func gitReason(out string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	line = strings.TrimSpace(exitStatus.ReplaceAllString(line, ""))
	if strings.HasPrefix(line, "git ") {
		if _, rest, ok := strings.Cut(line, ": "); ok {
			line = rest
		}
	}
	return line
}

var exitStatus = regexp.MustCompile(` \(exit status \d+\)$`)

// pickRemote picks branch.<b>.remote, else origin, else the only remote; ok is
// false with no remote. Several remotes and none picked is an error asking you
// to set branch.<b>.remote: reeve adds no config key of its own.
func pickRemote(remotes []string, branchRemote string, set bool, branch string) (remote string, ok bool, err error) {
	if len(remotes) == 0 {
		return "", false, nil
	}
	has := map[string]bool{}
	for _, x := range remotes {
		has[x] = true
	}
	switch {
	case set && has[branchRemote]:
		return branchRemote, true, nil
	case has["origin"]:
		return "origin", true, nil
	case len(remotes) == 1:
		return remotes[0], true, nil
	}
	return "", false, fmt.Errorf("the repo has several remotes (%s) and none is origin; choose one: git config branch.%s.remote <remote>", strings.Join(remotes, ", "), branch)
}

// push pushes only the session's branch, refs/heads/<b>:refs/heads/<b>. A copy
// that diverged (reeve done rebased) is re-pushed with --force-with-lease on its
// sha; nothing else is ever forced. Without a remote it succeeds after the local checks.
func (r *run) push() int {
	remote, ok, err := r.pushRemote()
	if err != nil {
		r.record(Step{Name: "push", Status: Failed, Note: err.Error()})
		fmt.Fprintf(r.o.Stderr, "reeve done: %v\n", err)
		return ExitFail
	}
	if !ok {
		r.record(Step{Name: "push", Status: Skipped, Note: "no remote"})
		fmt.Fprintln(r.o.Stdout, "reeve done: the repo has no remote, so the branch stays local; the local checks passed")
		return ExitOK
	}
	s := r.step("push", func(s *Step) {
		s.Note = "to " + remote
		lease, err := r.leaseFor(remote)
		if err != nil {
			s.Status, s.Note, s.Output = Failed, "can't read "+remote+"'s copy of the branch", err.Error()
			return
		}
		if lease != "" {
			s.Note += ", --force-with-lease (the branch was rebased)"
		}
		if err := gitx.PushBranch(r.root, remote, r.branch, lease); err != nil {
			s.Status, s.Note, s.Output = Failed, "git push to "+remote+" failed", err.Error()
		}
	})
	if s.Status == Failed {
		fmt.Fprintf(r.o.Stderr, "reeve done: %s\n%s\n", s.Note, strings.TrimSpace(s.Output))
		return ExitFail
	}
	fmt.Fprintf(r.o.Stdout, "reeve done: pushed %s to %s\n", r.branch, remote)
	r.carryDeclined()
	return ExitOK
}

// leaseFacts are what leaseDecision needs about the remote's copy of the
// branch. An error reading one is kept for leaseDecision to return in its turn.
type leaseFacts struct {
	remote, branch string
	sha            string // the remote's copy; "" when it has none
	known          bool   // its commit is here
	inHead         bool
	inHeadErr      error
	tracking       string // refs/remotes/<remote>/<b>
	preRebase      bool   // the branch tip before the rebase is known
	inPreRebase    bool
	inPreRebaseErr error
}

func (r *run) leaseFor(remote string) (string, error) {
	f, err := r.gatherLease(remote)
	if err != nil {
		return "", err
	}
	return leaseDecision(f)
}

func (r *run) gatherLease(remote string) (leaseFacts, error) {
	f := leaseFacts{remote: remote, branch: r.branch, preRebase: r.preRebase != ""}
	sha, err := gitx.RemoteBranch(r.root, remote, r.branch)
	if err != nil || sha == "" {
		return f, err
	}
	f.sha = sha
	if f.known = gitx.HasObject(r.root, sha+"^{commit}"); !f.known {
		return f, nil
	}
	// Each lookup only when leaseDecision gets that far, so a push runs no
	// extra git.
	if f.inHead, f.inHeadErr = gitx.IsAncestor(r.root, sha, "HEAD"); f.inHead || f.inHeadErr != nil {
		return f, nil
	}
	if f.tracking, _ = gitx.RevParse(r.root, "refs/remotes/"+remote+"/"+r.branch); f.tracking == sha {
		return f, nil
	}
	if f.preRebase {
		f.inPreRebase, f.inPreRebaseErr = gitx.IsAncestor(r.root, sha, r.preRebase)
	}
	return f, nil
}

// leaseDecision is the sha to lease on, or "" for a plain push. It overwrites
// only a copy this run accounts for: refs/remotes/<remote>/<b>, or an ancestor
// of the branch tip before this run's rebase. Anything else is someone else's
// work: an error, never a force.
func leaseDecision(f leaseFacts) (string, error) {
	if f.sha == "" {
		return "", nil
	}
	moved := fmt.Errorf("%s's %s has commits this branch doesn't account for (%s); someone else may have pushed there. Fetch and look (git fetch %s; git log %s/%s), then sort it out by hand", f.remote, f.branch, short(f.sha), f.remote, f.remote, f.branch)
	switch {
	case !f.known:
		return "", moved
	case f.inHeadErr != nil:
		return "", f.inHeadErr
	case f.inHead:
		return "", nil
	case f.tracking == f.sha:
		return f.sha, nil
	case !f.preRebase:
		return "", moved
	case f.inPreRebaseErr != nil:
		return "", f.inPreRebaseErr
	case f.inPreRebase:
		return f.sha, nil
	}
	return "", moved
}
