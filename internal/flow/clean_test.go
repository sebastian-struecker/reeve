package flow

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestHoldsLocalFile(t *testing.T) {
	t.Parallel()
	locals := []string{".claude/settings.local.json"}
	tests := []struct {
		path string
		want bool
	}{
		{".claude/", true},
		{".claude/settings.local.json", false}, // a file, listed already
		{".cla/", false},
		{"node_modules/", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()
			if got := holdsLocalFile(tt.path, locals); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestKeepReasonFrom(t *testing.T) {
	t.Parallel()
	unchanged := func(p string) bool { return p == ".claude/settings.local.json" }
	rebuilt := func(p string) bool { return p == "node_modules/" }
	tests := []struct {
		name string
		list []gitx.Change
		want string
	}{
		{"a clean worktree goes", nil, ""},
		{"an unchanged settings copy goes", []gitx.Change{{Code: "!!", Path: ".claude/settings.local.json"}}, ""},
		{"a change keeps it", []gitx.Change{{Code: "!!", Path: ".env"}, {Code: " M", Path: "a.go"}},
			"its worktree /w has uncommitted changes"},
		{"an ignored file keeps it", []gitx.Change{{Code: "!!", Path: ".env"}},
			"its worktree /w has 1 ignored path (.env); move or delete it, then run reeve clean again"},
		{"an edited settings copy counts as ignored", []gitx.Change{{Code: "!!", Path: ".env"}, {Code: "!!", Path: ".faketool/settings.json"}},
			"its worktree /w has 2 ignored paths (.env, .faketool/settings.json); move or delete them, then run reeve clean again"},
		{"build output goes", []gitx.Change{{Code: "!!", Path: "node_modules/"}}, ""},
		{"build output beside .env: only .env is named", []gitx.Change{{Code: "!!", Path: ".env"}, {Code: "!!", Path: "node_modules/"}},
			"its worktree /w has 1 ignored path (.env); move or delete it, then run reeve clean again"},
		{"an ignored folder is one path", []gitx.Change{{Code: "!!", Path: "cache/"}},
			"its worktree /w has 1 ignored path (cache/); move or delete it, then run reeve clean again"},
		{"past five paths, the rest is counted", []gitx.Change{
			{Code: "!!", Path: "a"}, {Code: "!!", Path: "b"}, {Code: "!!", Path: "c"}, {Code: "!!", Path: "d"},
			{Code: "!!", Path: "e"}, {Code: "!!", Path: "f"}, {Code: "!!", Path: "g"}},
			"its worktree /w has 7 ignored paths (a, b, c, d, e and 2 more); move or delete them, then run reeve clean again"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := keepReasonFrom("/w", tt.list, unchanged, rebuilt); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// reeveRepo makes a reeve repo named name in a new folder, and returns its path,
// symlinks resolved.
func reeveRepo(t *testing.T, name string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(root, name)
	testenv.Write(t, filepath.Join(repo, config.ConfigPath), config.VersionLine())
	testenv.Git(t, repo, "init", "-q", "-b", "main")
	testenv.Git(t, repo, "add", "-A")
	testenv.Git(t, repo, "commit", "-q", "-m", "init")
	return repo
}

// mergedSession starts a session in repo and merges a commit of it into main.
func mergedSession(t *testing.T, repo, slug string) {
	t.Helper()
	if _, err := startIn(t, repo, slug, "chore"); err != nil {
		t.Fatal(err)
	}
	testenv.Git(t, WorktreePath(repo, slug), "commit", "-q", "--allow-empty", "-m", slug)
	testenv.Git(t, repo, "merge", "-q", "--ff-only", "chore/"+slug)
}

func cleanIn(dir string) (string, error) {
	var out bytes.Buffer
	err := Clean(CleanOptions{Dir: dir, Stdout: &out})
	return out.String(), err
}

// Boundary: git's worktrees, branches and config; the worktrees folder on disk.
func TestCleanRepo(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	if out, err := cleanIn(repo); err != nil || out != "nothing to clean: no merged reeve branches\n" {
		t.Fatalf("nothing merged: %q, %v", out, err)
	}
	mergedSession(t, repo, "done")
	mergedSession(t, repo, "dirty")
	testenv.Write(t, filepath.Join(WorktreePath(repo, "dirty"), "new.txt"), "x")
	if _, err := startIn(t, repo, "open", "fix"); err != nil {
		t.Fatal(err)
	}
	out, err := cleanIn(repo)
	if err != nil || !strings.Contains(out, "removed chore/done (merged into main)\n") ||
		!strings.Contains(out, "kept chore/dirty: its worktree "+WorktreePath(repo, "dirty")+" has uncommitted changes") || strings.Contains(out, "open") {
		t.Fatalf("%q, %v", out, err)
	}
	if _, err := os.Stat(WorktreePath(repo, "done")); err == nil {
		t.Error("the merged worktree is left")
	}
	if typ, _ := state.GetType(repo, "chore/done"); typ != "" || testenv.Git(t, repo, "branch", "--list", "chore/done") != "" {
		t.Errorf("branch or reeve-type %q left", typ)
	}
	if _, err := os.Stat(WorktreePath(repo, "open")); err != nil {
		t.Errorf("the open session's worktree: %v", err)
	}
	os.Remove(filepath.Join(WorktreePath(repo, "dirty"), "new.txt"))
	testenv.Git(t, WorktreePath(repo, "open"), "commit", "-q", "--allow-empty", "-m", "open")
	testenv.Git(t, repo, "merge", "-q", "--ff-only", "fix/open")
	if _, err := cleanIn(repo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(WorktreePath(repo, "open"))); err == nil {
		t.Error("the emptied worktrees folder is left")
	}
}

// Boundary: git fails to delete one session's branch (a stale ref lock).
func TestCleanContinuesPastAFailure(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	mergedSession(t, repo, "stuck")
	mergedSession(t, repo, "api")
	testenv.Write(t, filepath.Join(repo, ".git/refs/heads/chore/stuck.lock"), "")
	out, err := cleanIn(repo)
	if err == nil || !strings.Contains(err.Error(), "chore/stuck") {
		t.Errorf("error %v", err)
	}
	if !strings.Contains(out, "removed chore/api") {
		t.Errorf("api not cleaned: %q", out)
	}
}

// Boundary: git's records of worktrees whose folders are gone, one of them
// locked (git worktree prune skips a locked one).
func TestCleanSessionWorktreeGone(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	mergedSession(t, repo, "plain")
	mergedSession(t, repo, "locked")
	testenv.Git(t, repo, "worktree", "lock", WorktreePath(repo, "locked"))
	if err := os.RemoveAll(filepath.Dir(WorktreePath(repo, "plain"))); err != nil {
		t.Fatal(err)
	}
	out, err := cleanIn(repo)
	if err != nil || !strings.Contains(out, "removed chore/plain") || !strings.Contains(out, "removed chore/locked") {
		t.Fatalf("%q, %v", out, err)
	}
	if left := testenv.Git(t, repo, "branch", "--list", "chore/*"); left != "" {
		t.Errorf("branches left: %q", left)
	}
}

// Boundary: a session's worktree moved out of reeve's folder by hand.
func TestCleanSessionMovedWorktree(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "lib")
	if _, err := startIn(t, repo, "side", "chore"); err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	testenv.Git(t, repo, "worktree", "move", WorktreePath(repo, "side"), filepath.Join(elsewhere, "side"))
	testenv.Git(t, filepath.Join(elsewhere, "side"), "commit", "-q", "--allow-empty", "-m", "side")
	testenv.Git(t, repo, "merge", "-q", "--ff-only", "chore/side")
	if out, err := cleanIn(repo); err != nil || !strings.Contains(out, "removed chore/side") {
		t.Fatalf("%q, %v", out, err)
	}
	if _, err := os.Stat(elsewhere); err != nil {
		t.Errorf("another parent was removed: %v", err)
	}
}

// Boundary: git's !! status for ignored files and the settings copy compared
// with main's on disk; git worktree remove would delete them with the worktree.
// The whole .claude/ is ignored, so git lists the folder and reeve looks in it.
func TestCleanKeepsIgnoredFilesAndEditedSettings(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	settings := ".claude/settings.local.json"
	testenv.Write(t, filepath.Join(repo, ".gitignore"), ".env\n.claude/\n")
	testenv.Git(t, repo, "add", ".gitignore")
	testenv.Git(t, repo, "commit", "-q", "-m", "ignore")
	testenv.Write(t, filepath.Join(repo, settings), "{}\n")
	report := filepath.Join(repo, ".git", "reeve", "keep.txt")
	testenv.Write(t, report, "x")

	mergedSession(t, repo, "local")
	wt := WorktreePath(repo, "local")
	testenv.Write(t, filepath.Join(wt, ".env"), "SECRET=1\n")
	testenv.Write(t, filepath.Join(wt, settings), "{\"edited\": true}\n")
	out, err := cleanIn(repo)
	if err != nil || !strings.Contains(out, "kept chore/local: its worktree "+wt+" has 2 ignored paths ("+settings+", .env)") {
		t.Fatalf("%q, %v", out, err)
	}
	for _, f := range []string{".env", settings} {
		if _, err := os.Stat(filepath.Join(wt, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}

	os.Remove(filepath.Join(wt, ".env"))
	testenv.Write(t, filepath.Join(wt, settings), "{}\n")
	if out, err := cleanIn(repo); err != nil || !strings.Contains(out, "removed chore/local") {
		t.Fatalf("an unchanged settings copy: %q, %v", out, err)
	}
	if _, err := os.Stat(report); err != nil {
		t.Errorf(".git/reeve was touched: %v", err)
	}
}

// Boundary: git lists ignored build folders as one entry each, and git
// worktree remove deletes them with the worktree.
func TestCleanRemovesWorktreeWithOnlyBuildOutput(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	testenv.Write(t, filepath.Join(repo, ".gitignore"), "node_modules\ndist/\n")
	testenv.Git(t, repo, "add", ".gitignore")
	testenv.Git(t, repo, "commit", "-q", "-m", "ignore")

	mergedSession(t, repo, "built")
	wt := WorktreePath(repo, "built")
	testenv.Write(t, filepath.Join(wt, "node_modules", "a", "index.js"), "x")
	testenv.Write(t, filepath.Join(wt, "web", "node_modules", "b", "index.js"), "x")
	testenv.Write(t, filepath.Join(wt, "dist", "app.js"), "x")
	if out, err := cleanIn(repo); err != nil || !strings.Contains(out, "removed chore/built") {
		t.Fatalf("%q, %v", out, err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("worktree left: %v", err)
	}
}

// Boundary: git lists an ignored file in a tracked dist/ alone, not dist/.
func TestCleanKeepsIgnoredFileInTrackedBuildFolder(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := reeveRepo(t, "app")
	testenv.Write(t, filepath.Join(repo, ".gitignore"), ".env\n")
	testenv.Write(t, filepath.Join(repo, "dist", "index.js"), "x")
	testenv.Git(t, repo, "add", ".gitignore", "dist")
	testenv.Git(t, repo, "commit", "-q", "-m", "dist")

	mergedSession(t, repo, "secret")
	wt := WorktreePath(repo, "secret")
	testenv.Write(t, filepath.Join(wt, "dist", ".env"), "SECRET=1\n")
	if out, err := cleanIn(repo); err != nil || !strings.Contains(out, "kept chore/secret: its worktree "+wt+" has 1 ignored path (dist/.env)") {
		t.Fatalf("%q, %v", out, err)
	}
}

func TestLeaveHow(t *testing.T) {
	t.Parallel()
	exit := &provider.Provider{LeaveWorktree: "with exit"}
	other := &provider.Provider{LeaveWorktree: "with leave"}
	none := &provider.Provider{}
	tests := []struct {
		name string
		ps   []*provider.Provider
		want string
	}{
		{"no tools: nothing", nil, ""},
		{"a tool that only needs a cd: nothing", []*provider.Provider{none}, ""},
		{"one way among the tools: it", []*provider.Provider{none, exit, exit}, "with exit"},
		{"ways that differ: nothing", []*provider.Provider{exit, other}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := leaveHow(tt.ps); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInWorktreeReason(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, leave, want string
	}{
		{"a human or a cd: move", "", "you are in its worktree /w; move to /r and run reeve clean again"},
		{"a tool that ties its session: leave first", "with exit", "you are in its worktree /w; leave it with exit, then run reeve clean again from /r"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := inWorktreeReason("/w", "/r", tt.leave); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
