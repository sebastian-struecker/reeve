package flow

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestSetupResult(t *testing.T) {
	t.Parallel()
	line := config.Line{Dir: "web", Run: "npm ci"}
	long := strings.Repeat("noise\n", 30) + "npm ERR! missing lockfile\n"
	cases := []struct {
		name string
		r    setupRun
		want string
	}{
		{"ok", setupRun{line: line, took: 1500 * time.Millisecond}, "  ok in 1.5s\n"},
		{"failed: the end of its output", setupRun{line: line, code: 1, output: "a\nb\n"}, "  failed (exit 1) after 0.0s\n  | a\n  | b\n"},
		{"couldn't start", setupRun{line: line, err: errors.New("chdir web: no such file")}, "  failed (chdir web: no such file) after 0.0s\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := setupResult(c.r); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
	got := setupResult(setupRun{line: line, code: 1, output: long})
	if n := strings.Count(got, "  | "); n != setupTail || !strings.HasSuffix(got, "  | npm ERR! missing lockfile\n") {
		t.Errorf("a long output shows its last %d lines, got %d:\n%s", setupTail, n, got)
	}
}

// Boundary: main's setup lines run in the new worktree, each in its folder.
// A failing one doesn't stop the others, and the session is still made.
func TestStartRunsSetup(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	cfg := fakeConfig + "commands:\n  setup:\n    - touch root-done\n    - {dir: web, run: echo broken >&2; exit 3}\n    - {dir: api, run: touch api-done}\n"
	repo := testenv.Repo(t, map[string]string{config.ConfigPath: cfg, "web/x": "", "api/x": ""})
	out, err := startIn(t, repo, "x", "feature")
	if err != nil {
		t.Fatal(err)
	}
	wt := WorktreePath(repo, "x")
	for _, f := range []string{"root-done", "api/api-done"} {
		if _, err := os.Stat(filepath.Join(wt, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	for _, want := range []string{
		"Setting up: touch root-done\n  ok in ",
		"Setting up: web: echo broken >&2; exit 3\n  failed (exit 3) after ",
		"  | broken\n",
		"Setup failed for 1 of 3 line(s); the session is made: once fixed, run reeve setup in the worktree.\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if got := testenv.Git(t, wt, "branch", "--show-current"); got != "feature/x" {
		t.Errorf("checked out %q", got)
	}
}
