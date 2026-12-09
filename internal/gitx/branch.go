package gitx

// DeleteBranch deletes branch whether or not it is merged.
func DeleteBranch(dir, branch string) error {
	_, err := run(dir, "branch", "-D", branch)
	return err
}

// ValidBranchName: git accepts name as a new branch.
func ValidBranchName(dir, name string) bool {
	_, err := run(dir, "check-ref-format", "--branch", name)
	return err == nil
}
