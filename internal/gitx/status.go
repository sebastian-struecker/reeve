package gitx

import "strings"

// Change is one line of `git status --porcelain`: Code is its two status
// letters ("M ", "??", "!!"), Path the rest as git printed it.
type Change struct {
	Code, Path string
}

// String is the line as git printed it.
func (c Change) String() string { return c.Code + " " + c.Path }

// StatusOpts: AllUntracked lists the files in untracked folders instead of
// the folder; Ignored adds ignored files ("!!"). IgnoredFolders, with
// Ignored, lists a folder an ignore pattern matches as one entry, without
// walking it (node_modules/), even with AllUntracked.
type StatusOpts struct {
	AllUntracked, Ignored, IgnoredFolders bool
}

// Status lists what differs from HEAD in dir's worktree, limited to paths
// when given.
func Status(dir string, o StatusOpts, paths ...string) ([]Change, error) {
	out, err := run(dir, statusArgs(o, paths)...)
	if err != nil {
		return nil, err
	}
	return parseStatus(out), nil
}

func statusArgs(o StatusOpts, paths []string) []string {
	args := []string{"status", "--porcelain"}
	switch {
	case o.Ignored && o.IgnoredFolders:
		args = append(args, "--ignored=matching")
	case o.Ignored:
		args = append(args, "--ignored")
	}
	if o.AllUntracked {
		args = append(args, "--untracked-files=all")
	}
	if len(paths) > 0 {
		args = append(append(args, "--"), paths...)
	}
	return args
}

func parseStatus(out []byte) []Change {
	var list []Change
	for _, line := range strings.Split(string(out), "\n") {
		if len(line) > 3 {
			list = append(list, Change{Code: line[:2], Path: line[3:]})
		}
	}
	return list
}
