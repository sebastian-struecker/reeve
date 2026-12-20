package gitx

import (
	"fmt"
	"strings"
)

// BranchRemote is the remote branch goes to and comes from: reeve done pushes
// a session there, and reeve's reference-transaction hook asks it for main.
func BranchRemote(dir, branch string) (remote string, ok bool, err error) {
	remotes, err := Remotes(dir)
	if err != nil || len(remotes) == 0 {
		return "", false, err
	}
	b, set, err := ConfigGet(dir, "branch."+branch+".remote")
	if err != nil {
		return "", false, err
	}
	return ChooseRemote(remotes, b, set, branch)
}

// ChooseRemote picks branch.<b>.remote, else origin, else the only remote; ok
// is false with no remote. Several remotes and none picked is an error asking
// you to set branch.<b>.remote: reeve adds no config key of its own. The
// reference-transaction hook picks the same way in shell.
func ChooseRemote(remotes []string, branchRemote string, set bool, branch string) (remote string, ok bool, err error) {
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

// TrackingRef is where FetchBranch keeps remote's branch.
func TrackingRef(remote, branch string) string { return "refs/remotes/" + remote + "/" + branch }

// FetchBranch fetches branch from remote into refs/remotes/<remote>/<branch>
// and returns its sha.
func FetchBranch(dir, remote, branch string) (string, error) {
	tracking := TrackingRef(remote, branch)
	if _, err := runLocked(dir, "fetch", "--quiet", "--no-tags", remote, "+"+BranchRef(branch)+":"+tracking); err != nil {
		return "", err
	}
	return RevParse(dir, tracking)
}

// FastForward moves the branch checked out in wt, and its files, to sha;
// git refuses a move that isn't a fast-forward or would overwrite changes.
func FastForward(wt, sha string) error {
	_, err := runLocked(wt, "merge", "--ff-only", "--quiet", sha)
	return err
}

// MoveBranch points branch at to, only while it is still at from.
func MoveBranch(dir, branch, to, from string) error {
	_, err := runRefLocked(dir, "update-ref", BranchRef(branch), to, from)
	return err
}

// UpstreamGone: branch tracks a remote branch that is gone, as after a
// fetch with prune once its pull request was merged and the branch deleted.
// A branch that tracks nothing isn't gone.
func UpstreamGone(dir, branch string) (bool, error) {
	ref := BranchRef(branch)
	out, err := run(dir, "for-each-ref", "--format=%(refname)%00%(upstream:track)", ref)
	if err != nil {
		return false, err
	}
	return parseUpstreamTrack(out, ref) == "[gone]", nil
}

// parseUpstreamTrack picks ref's line: the pattern also matches refs below it.
func parseUpstreamTrack(out []byte, ref string) string {
	for _, l := range strings.Split(string(out), "\n") {
		if name, track, ok := strings.Cut(l, "\x00"); ok && name == ref {
			return track
		}
	}
	return ""
}
