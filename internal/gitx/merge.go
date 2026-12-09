package gitx

// MergeCheck is what merging a branch into onto would do.
type MergeCheck struct {
	Conflicts []string // files the merge would conflict in
	Changes   []string // files a clean merge would change on onto
}

// ChangesNothing: onto holds the branch's changes already, as after a squash
// or rebase merge.
func (m MergeCheck) ChangesNothing() bool {
	return len(m.Conflicts) == 0 && len(m.Changes) == 0
}

// TryMerge merges branch into onto without touching a worktree (git 2.38's
// merge-tree --write-tree).
func TryMerge(dir, branch, onto string) (MergeCheck, error) {
	out, err := run(dir, "merge-tree", "--write-tree", "--no-messages", "--name-only", "-z", BranchRef(onto), BranchRef(branch))
	if exitCode(err) == 1 {
		_, conflicts := parseMergeTree(out)
		return MergeCheck{Conflicts: conflicts}, nil
	}
	if err != nil {
		return MergeCheck{}, err
	}
	tree, _ := parseMergeTree(out)
	files, err := DiffFiles(dir, BranchRef(onto), tree)
	if err != nil {
		return MergeCheck{}, err
	}
	var changes []string
	for _, f := range files {
		changes = append(changes, f.Path)
	}
	return MergeCheck{Changes: changes}, nil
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
