package flow

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestFormatSessions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		sessions []state.Session
		want     string
	}{
		{"no sessions", nil, "app (/r/app)\n  no reeve sessions\n"},
		{"columns padded to the longest", []state.Session{
			{Branch: "feature/coverage", Type: "feature", Worktree: "/r/app-worktrees/coverage"},
			{Branch: "fix/x", Type: "fix"},
		}, "app (/r/app)\n" +
			"feature/coverage  feature  /r/app-worktrees/coverage\n" +
			"fix/x             fix      (no worktree)\n"},
		{"report and merged", []state.Session{
			{Branch: "chore/tidy", Type: "chore", Worktree: "/w", Merged: true, Report: "/r/report.md"},
		}, "app (/r/app)\n" +
			"chore/tidy  chore  /w  merged: run `reeve clean`\n" +
			"    report: /r/report.md\n" +
			"  1 merged session: run `reeve clean`\n"},
		{"how the last done ended", []state.Session{
			{Branch: "fix/x", Type: "fix", Worktree: "/w", Outcome: "waiting for your approval", Report: "/r/report.md"},
		}, "app (/r/app)\n" +
			"fix/x  fix  /w\n" +
			"    last done: waiting for your approval\n" +
			"    report: /r/report.md\n"},
		{"commits since the last done", []state.Session{
			{Branch: "fix/x", Type: "fix", Worktree: "/w", Outcome: "pushed", Moved: true},
		}, "app (/r/app)\n" +
			"fix/x  fix  /w\n" +
			"    last done: pushed (the branch has commits since)\n"},
		{"remote branch gone, not merged", []state.Session{
			{Branch: "fix/x", Type: "fix", Worktree: "/w", Gone: true, NotMerged: "merging it into main conflicts in a.go"},
			{Branch: "fix/y", Type: "fix", Gone: true, NotMerged: "it changes no file"},
			{Branch: "fix/z", Type: "fix", Worktree: "/my w", Gone: true, NotMerged: "merging it into main conflicts"},
		}, "app (/r/app)\n" +
			"fix/x  fix  /w\n" +
			"    its remote branch is gone, but it isn't merged: merging it into main conflicts in a.go\n" +
			"    if main has its work (its pull request merged a newer version), delete it yourself: git worktree remove /w && git branch -D fix/x\n" +
			"fix/y  fix  (no worktree)\n" +
			"    its remote branch is gone, but it isn't merged: it changes no file\n" +
			"    if main has its work (its pull request merged a newer version), delete it yourself: git branch -D fix/y\n" +
			"fix/z  fix  /my w\n" +
			"    its remote branch is gone, but it isn't merged: merging it into main conflicts\n" +
			"    if main has its work (its pull request merged a newer version), delete it yourself: git worktree remove '/my w' && git branch -D fix/z\n"},
		{"not merged, remote branch there: no reason shown", []state.Session{
			{Branch: "fix/x", Type: "fix", Worktree: "/w", NotMerged: "merging it into main would change a.go"},
		}, "app (/r/app)\n" +
			"fix/x  fix  /w\n"},
		{"merged ones counted", []state.Session{
			{Branch: "a/x", Type: "a", Worktree: "/w", Merged: true}, {Branch: "b/y", Type: "b", Worktree: "/v", Merged: true},
		}, "app (/r/app)\n" +
			"a/x  a  /w  merged: run `reeve clean`\n" +
			"b/y  b  /v  merged: run `reeve clean`\n" +
			"  2 merged sessions: run `reeve clean`\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := formatSessions("/r/app", tt.sessions); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func statusIn(dir string) (string, error) {
	var out bytes.Buffer
	err := Status(StatusOptions{Dir: dir, Stdout: &out})
	return out.String(), err
}

// Boundary: config.Initialized and gitx.MainWorktree on real folders.
func TestStatusNeedsAReeveRepo(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	plain := testenv.Repo(t, nil)
	if _, err := statusIn(plain); !errors.Is(err, config.ErrNotInitialized) {
		t.Errorf("not set up: %v", err)
	}
	if _, err := statusIn(t.TempDir()); err == nil {
		t.Error("outside a repo: no error")
	}
}

// Boundary: everything status reads in a real repo with a session; it
// writes nothing there.
func TestStatusIsReadOnly(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	if _, err := startIn(t, repo, "x", "fix"); err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		return testenv.Git(t, repo, "status", "--porcelain", "--ignored", "--untracked-files=all") +
			testenv.Git(t, repo, "config", "--list", "--local") + testenv.Git(t, repo, "worktree", "list") + listDir(t, filepath.Join(repo, ".git/reeve"))
	}
	before := snapshot()
	out, err := statusIn(repo)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "fix/x  fix  "+WorktreePath(repo, "x")) {
		t.Errorf("stdout:\n%s", out)
	}
	if after := snapshot(); after != before {
		t.Errorf("status changed the repo:\n%s\nto\n%s", before, after)
	}
}

func listDir(t *testing.T, dir string) string {
	t.Helper()
	var names []string
	filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
		names = append(names, p)
		return err
	})
	return strings.Join(names, "\n")
}
