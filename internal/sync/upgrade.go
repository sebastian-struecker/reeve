// Package sync keeps a repo's reeve files in step with this reeve: the .gitignore
// block, reeve init --upgrade, and the drift check.
package sync

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
)

const UpgradeHint = "reeve start upgrade-reeve --type chore"

type UpgradeOptions struct {
	Dir            string
	Stdout, Stderr io.Writer
}

// Upgrade rewrites reeve's .gitignore block for this reeve and the providers
// in the branch's .reeve/config.yaml. It lands like any change, so it refuses
// on main (settings are read from there). It never commits.
func Upgrade(o UpgradeOptions) error {
	root, branch, err := upgradeBranch(o.Dir)
	if err != nil {
		return err
	}
	data, err := readBranchConfig(filepath.Join(root, config.ConfigPath))
	if err != nil {
		return err
	}
	plan, err := branchGitignore(root, data)
	if err != nil {
		return err
	}
	for _, n := range plan.notes {
		fmt.Fprintf(o.Stderr, "note: %s\n", n)
	}
	block, err := plan.write(root)
	if err != nil {
		return err
	}
	fmt.Fprint(o.Stdout, upgradeSummary(block.Changed, branch))
	return nil
}

func upgradeBranch(dir string) (root, branch string, err error) {
	if root, err = gitx.RepoRoot(dir); err != nil {
		return "", "", err
	}
	branch, err = gitx.CurrentBranch(root)
	return root, branch, upgradeRefusal(branch, err)
}

func upgradeRefusal(branch string, err error) error {
	switch {
	case errors.Is(err, gitx.ErrDetached):
		return fmt.Errorf("reeve init --upgrade runs on a branch (%v): %s", err, UpgradeHint)
	case err != nil:
		return fmt.Errorf("can't tell which branch this is: %w", err)
	case branch == gitx.DefaultBranch:
		return fmt.Errorf("you are on %s; the upgrade lands like any change, through a branch and reeve done: %s, then reeve init --upgrade there", branch, UpgradeHint)
	}
	return nil
}

func readBranchConfig(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("this branch has no %s; reeve init sets reeve up (on %s)", config.ConfigPath, gitx.DefaultBranch)
	}
	return data, err
}

// branchGitignore plans the block for the branch config's providers.
func branchGitignore(root string, data []byte) (gitignorePlan, error) {
	c, err := config.ParseConfig(config.ConfigPath, data)
	if err != nil {
		return gitignorePlan{}, err
	}
	return planGitignore(root, GitignoreLines(c.Providers))
}

func upgradeSummary(changed bool, branch string) string {
	if !changed {
		return "unchanged  reeve's block in .gitignore\n\nNothing to upgrade.\n"
	}
	return fmt.Sprintf("rewrote    reeve's block in .gitignore\n\nCommit this on %s and finish with reeve done (reeve never commits).\n", branch)
}
