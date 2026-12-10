package gitx

// MergeCheck is what merging a branch into onto would do.
type MergeCheck struct {
	Same     bool // the merge would leave onto's tree as it is
	Conflict bool // the merge would conflict
	// Files are the files that conflict, or that a clean merge changes. Some
	// conflicts (a split directory rename) name no file, and a diff may not
	// show every change, so Files can be empty when Same is false.
	Files []string
}

// TryMerge merges branch into onto without touching a worktree (git 2.38's
// merge-tree --write-tree). Same is decided by tree ids alone: a diff
// follows the user's config (diff.ignoreSubmodules) and could hide a change.
func TryMerge(dir, branch, onto string) (MergeCheck, error) {
	out, err := run(dir, "merge-tree", "--write-tree", "--no-messages", "--name-only", "-z", BranchRef(onto), BranchRef(branch))
	if exitCode(err) == 1 {
		_, conflicts := parseMergeTree(out)
		return MergeCheck{Conflict: true, Files: conflicts}, nil
	}
	if err != nil {
		return MergeCheck{}, err
	}
	tree, _ := parseMergeTree(out)
	own, err := TreeOf(dir, BranchRef(onto))
	if err != nil || tree == own {
		return MergeCheck{Same: err == nil}, err
	}
	files, err := DiffFiles(dir, BranchRef(onto), tree)
	if err != nil {
		return MergeCheck{}, err
	}
	m := MergeCheck{}
	for _, f := range files {
		m.Files = append(m.Files, f.Path)
	}
	return m, nil
}

// parseMergeTree reads `merge-tree --write-tree --name-only -z` without
// messages: the tree, then the files that conflict.
func parseMergeTree(out []byte) (tree string, conflicts []string) {
	f := splitNUL(out)
	if len(f) == 0 {
		return "", nil
	}
	return f[0], f[1:]
}
