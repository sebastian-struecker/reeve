package done

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
)

// rebase aborts on a conflict, so the branch is exactly as it was.
func (r *run) rebase(s *Step) {
	err := gitx.Rebase(r.root, gitx.BranchRef(gitx.DefaultBranch))
	if err != nil {
		s.Status, s.Output = Failed, rebaseOutput(err)
	}
}

func rebaseOutput(err error) string {
	var re *gitx.RebaseError
	switch {
	case !errors.As(err, &re) || !re.Stopped:
		return fmt.Sprintf("rebase on %s failed: %v", gitx.DefaultBranch, err)
	case re.AbortErr != nil:
		return fmt.Sprintf("rebase on %s failed (%v), and so did git rebase --abort (%v); check the worktree by hand", gitx.DefaultBranch, err, re.AbortErr)
	case len(re.Conflicts) > 0:
		return fmt.Sprintf("rebase on %s stopped on a conflict in: %s\nThe rebase was aborted; the branch is as it was. Rebase by hand (git rebase %s), resolve, commit, and rerun reeve done.",
			gitx.DefaultBranch, strings.Join(re.Conflicts, ", "), gitx.DefaultBranch)
	}
	return fmt.Sprintf("rebase on %s failed (%v); it was aborted and the branch is as it was", gitx.DefaultBranch, err)
}
