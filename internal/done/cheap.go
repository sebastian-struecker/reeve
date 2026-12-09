package done

import "github.com/sebastian-struecker/reeve/internal/gitx"

// cheapStage runs the secrets scan first, alone, then at the same time the
// branch config, reviewer and test-file checks and the lint then audit steps. It returns
// false when one failed: then no reviewer starts.
func (r *run) cheapStage() bool {
	if !r.o.Skips.Checks && !r.secretsStep() {
		return false
	}
	fs := []func() Step{
		func() Step { return r.d.step("branch config", r.branchConfigStep) },
		func() Step { return r.d.step("reviewers", r.checkReviewers) },
		func() Step { return r.d.step("test files", r.testFilesStep) },
	}
	if r.o.Skips.Checks {
		fs = append(fs, func() Step { return skipped("secrets scan", "--skip-checks") })
		return r.runCheap(append(fs, r.lintAndAuditSteps(true, "--skip-checks")...))
	}
	return r.runCheap(append(fs, r.lintAndAuditSteps(false, "")...))
}

func (r *run) runCheap(fs []func() Step) bool {
	steps := parallel(fs...)
	r.record(steps...)
	return !anyFailed(steps)
}

// recordChanges keeps the files the branch changes against main.
func (r *run) recordChanges() error {
	files, err := r.changedFiles()
	if err != nil {
		return err
	}
	r.files = files
	return nil
}

// changedFiles lists a rename as a delete plus an add.
func (r *run) changedFiles() ([]gitx.FileStatus, error) {
	return gitx.DiffFiles(r.root, gitx.BranchRef(gitx.DefaultBranch), "HEAD")
}

// branchConfigStep fails on a branch config that doesn't load: merged, it
// would stop reeve on every branch, and its changes can't be checked.
func (r *run) branchConfigStep(s *Step) {
	if _, err := r.d.readBranch(r.root); err != nil {
		s.Status, s.Note = Failed, "fix it on this branch"
		s.Output = err.Error()
		return
	}
	s.Note = "loads"
}
