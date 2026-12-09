package sync

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func reeveRepo(t *testing.T) string {
	t.Helper()
	return testenv.Repo(t, map[string]string{config.ConfigPath: config.VersionLine() + "commits: plain\nproviders: [claude]\n"})
}

func upgrade(t *testing.T, dir string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := Upgrade(UpgradeOptions{Dir: dir, Stdout: &out, Stderr: &out})
	return out.String(), err
}

func TestUpgradeRefusal(t *testing.T) {
	t.Parallel()
	detached := fmt.Errorf("%w: not a symbolic ref", gitx.ErrDetached)
	for _, tc := range []struct {
		name   string
		branch string
		err    error
		want   []string // in the error; none for no error
	}{
		{"on a branch", "chore/upgrade-reeve", nil, nil},
		{"on main", gitx.DefaultBranch, nil, []string{"you are on main", UpgradeHint, "then reeve init --upgrade there"}},
		{"detached", "", detached, []string{"reeve init --upgrade runs on a branch", "not a symbolic ref", UpgradeHint}},
		{"git can't tell", "", errors.New("boom"), []string{"can't tell which branch this is: boom"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := upgradeRefusal(tc.branch, tc.err)
			if (err != nil) != (tc.want != nil) {
				t.Fatalf("err = %v", err)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%q lacks %q", err, w)
				}
			}
		})
	}
}

func TestUpgradeSummary(t *testing.T) {
	t.Parallel()
	commit := "\nCommit this on x and finish with reeve done (reeve never commits).\n"
	for _, tc := range []struct {
		name    string
		changed bool
		want    string
	}{
		{"rewritten", true, "rewrote    reeve's block in .gitignore\n" + commit},
		{"unchanged", false, "unchanged  reeve's block in .gitignore\n\nNothing to upgrade.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := upgradeSummary(tc.changed, "x"); got != tc.want {
				t.Fatalf("got %q", got)
			}
		})
	}
}

// Boundary: the refusal comes before any file is written.
func TestUpgradeRefusesOnMainWritingNothing(t *testing.T) {
	testenv.Integration(t)
	repo := reeveRepo(t)
	if _, err := upgrade(t, repo); err == nil || !strings.Contains(err.Error(), "you are on main") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf(".gitignore written on main: %v", err)
	}
}

// Boundary: the .gitignore in a branch's worktree, for the branch config's
// providers.
func TestUpgradeRewritesTheBlockOnABranch(t *testing.T) {
	testenv.Integration(t)
	repo := reeveRepo(t)
	testenv.Git(t, repo, "checkout", "-q", "-b", "chore/upgrade-reeve")
	out, err := upgrade(t, repo)
	if err != nil {
		t.Fatal(err)
	}
	want := "rewrote    reeve's block in .gitignore\n\nCommit this on chore/upgrade-reeve and finish with reeve done (reeve never commits).\n"
	if out != want {
		t.Errorf("output:\n%s", out)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != wantBlock {
		t.Errorf(".gitignore:\n%q", got)
	}
	out, err = upgrade(t, repo)
	if err != nil || !strings.HasSuffix(out, "Nothing to upgrade.\n") {
		t.Fatalf("second run: %v\n%s", err, out)
	}
}

// Boundary: a broken block in the worktree is left as it is.
func TestUpgradeWithABrokenBlockWritesNothing(t *testing.T) {
	testenv.Integration(t)
	repo := reeveRepo(t)
	testenv.Git(t, repo, "checkout", "-q", "-b", "chore/upgrade-reeve")
	broken := "node_modules/\n# >>> reeve: managed by `reeve init`, removed by `reeve remove` >>>\n.claude/settings.local.json\n"
	testenv.Write(t, filepath.Join(repo, ".gitignore"), broken)
	if _, err := upgrade(t, repo); err == nil || !strings.Contains(err.Error(), "no end marker") {
		t.Fatalf("err = %v", err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != broken {
		t.Errorf(".gitignore changed:\n%q", got)
	}
}

// Boundary: the branch's worktree has no config file.
func TestUpgradeNeedsAConfigOnTheBranch(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	testenv.Git(t, repo, "checkout", "-q", "-b", "x")
	if _, err := upgrade(t, repo); err == nil || !strings.Contains(err.Error(), "reeve init sets reeve up") {
		t.Fatalf("err = %v", err)
	}
}
