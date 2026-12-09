package gitx

import "strings"

// Remotes lists the remotes' names.
func Remotes(dir string) ([]string, error) {
	out, err := run(dir, "remote")
	return strings.Fields(string(out)), err
}

// RemoteURL is the URL git fetches remote from, as git remote get-url gives
// it: insteadOf applied, from any config file.
func RemoteURL(dir, remote string) (string, error) {
	out, err := run(dir, "remote", "get-url", remote)
	return strings.TrimSpace(string(out)), err
}

// RemoteBranch is the sha of branch on remote, asked over the network, or ""
// when remote has no such branch.
func RemoteBranch(dir, remote, branch string) (string, error) {
	out, err := run(dir, "ls-remote", remote, BranchRef(branch))
	if err != nil {
		return "", err
	}
	return firstField(out), nil
}

func firstField(out []byte) string {
	if f := strings.Fields(string(out)); len(f) > 0 {
		return f[0]
	}
	return ""
}

// PushBranch is reeve done's push: only refs/heads/<branch>, setting upstream,
// marked with DonePushEnv so reeve's pre-push hook lets it through. With lease
// set it overwrites the remote's copy only while that is still at lease.
func PushBranch(dir, remote, branch, lease string) error {
	_, err := runEnv(dir, []string{DonePushEnv + "=1"}, pushArgs(remote, branch, lease)...)
	return err
}

func pushArgs(remote, branch, lease string) []string {
	ref := BranchRef(branch)
	args := []string{"push", "--quiet"}
	if lease != "" {
		args = append(args, "--force-with-lease="+ref+":"+lease)
	}
	return append(args, "-u", remote, ref+":"+ref)
}
