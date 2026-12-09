package done

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// reviewPrefix is followed by the pid of the reeve done that made the folder.
const reviewPrefix = "reeve-review-"

// reviewWorktree is a temporary worktree at the reviewed commit, outside the
// repo, so a reviewer command can't change the branch. cleanup is safe to call
// on an error.
func (r *run) reviewWorktree() (string, func(), error) {
	return gitx.TempWorktree(r.root, state.PidPattern(reviewPrefix), "review", r.headSHA)
}

// changedFiles lists what differs from the commit in wt, new files included.
func changedFiles(wt string) ([]string, error) {
	list, err := gitx.Status(wt, gitx.StatusOpts{AllUntracked: true})
	var files []string
	for _, c := range list {
		files = append(files, c.Path)
	}
	return files, err
}

// checkReviewers runs in the cheap stage, so a missing reviewer command costs
// seconds, not a test run.
func (r *run) checkReviewers(s *Step) {
	if r.o.Skips.Review {
		s.Status, s.Note = Skipped, "--skip-review"
		return
	}
	rvs := r.settings.Reviewers
	if len(rvs) == 0 {
		if r.settings.ReviewersSet {
			s.Status, s.Note = Skipped, "reviewers: [] in the config"
			return
		}
		s.Status, s.Note = Failed, "no reviewer configured"
		s.Output = noReviewerHelp()
		return
	}
	var missing []string
	for _, rv := range rvs {
		if name := commandName(rv.Run); name != "" && !r.installed(name) {
			missing = append(missing, fmt.Sprintf("reviewer %s needs %s, which isn't installed", rv.ID, name))
		}
	}
	if len(missing) > 0 {
		s.Status, s.Note = Failed, fmt.Sprintf("%d %s can't run", len(missing), textx.Plural(len(missing), "reviewer", "reviewers"))
		s.Output = strings.Join(missing, "\n") + "\nInstall it, or change reviewers: in " + config.ConfigPath + "; then rerun reeve done."
		return
	}
	s.Note = fmt.Sprintf("%d ready", len(rvs))
}

func noReviewerHelp() string {
	return "reeve done reviews every change, and this repo has no reviewer. Either:\n" +
		strings.Join(reevesync.NoReviewerOptions(), "\n")
}

// commandName is the first word after any VAR=value, or "" when the line
// starts with shell syntax reeve doesn't follow.
func commandName(line string) string {
	for _, w := range strings.Fields(line) {
		if strings.Contains(w, "=") && !strings.HasPrefix(w, "=") && !strings.ContainsAny(w[:strings.Index(w, "=")], "/$'\"") {
			continue
		}
		if strings.ContainsAny(w[:1], "({[!$'\"\\`<>|&;") {
			return ""
		}
		return w
	}
	return ""
}

// installed accepts a path relative to the repo, an absolute one, or a name on PATH.
func (r *run) installed(name string) bool {
	if strings.Contains(name, "/") {
		if !filepath.IsAbs(name) {
			name = filepath.Join(r.root, name)
		}
		fi, err := os.Stat(name)
		return err == nil && !fi.IsDir()
	}
	_, err := r.d.lookPath(name)
	return err == nil
}

// removeStaleReviewTrees removes the review worktrees and temporary folders a
// killed reeve done left (there is no signal handler), then prunes git's
// worktree list.
func (r *run) removeStaleReviewTrees() {
	if list, err := gitx.Worktrees(r.root); err == nil {
		for _, w := range list {
			parent := filepath.Dir(w.Path)
			if state.DeadPid(filepath.Base(parent), reviewPrefix) {
				gitx.RemoveWorktree(r.root, w.Path, true)
				os.RemoveAll(parent)
			}
		}
	}
	state.RemoveDead(os.TempDir(), reviewPrefix)
	gitx.PruneWorktrees(r.root)
}
