package gitx

import "strings"

// HasObject: rev names an object in this repo, such as sha+"^{commit}".
func HasObject(dir, rev string) bool {
	_, err := run(dir, "cat-file", "-e", rev)
	return err == nil
}

// MergeTree merges ours and theirs on base without touching a worktree and
// returns the resulting tree; a conflict is an error.
func MergeTree(dir, base, ours, theirs string) (string, error) {
	out, err := run(dir, "merge-tree", "--write-tree", "--merge-base="+base, ours, theirs)
	if err != nil {
		return "", err
	}
	tree, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return tree, nil
}
