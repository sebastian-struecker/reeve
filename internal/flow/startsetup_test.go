package flow

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestSetupResult(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("noise\n", setupTail+1) + "npm ERR! missing lockfile\n"
	cases := []struct {
		name string
		r    setupRun
		want string
	}{
		{"ok", setupRun{took: 1500 * time.Millisecond}, "  ok in 1.5s\n"},
		{"failed: its output", setupRun{code: 1, output: "a\nb\n"}, "  failed (exit 1) after 0.0s\n  | a\n  | b\n"},
		{"failed: the end of a long output", setupRun{code: 1, output: long},
			"  failed (exit 1) after 0.0s\n  | … (2 lines cut)\n" + strings.Repeat("  | noise\n", setupTail-1) + "  | npm ERR! missing lockfile\n"},
		{"couldn't start", setupRun{err: errors.New("chdir web: no such file")}, "  failed (chdir web: no such file) after 0.0s\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := setupResult(c.r); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

// Boundary: main's setup lines run in the new worktree, each in its folder.
// A failing one doesn't stop the others, the session is still made, and
// the full output is in the session's log.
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
	w, err := state.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Setup output: " + w.SetupLog("feature/x") + "\n",
		"Setting up: touch root-done\n  ok in ",
		"Setting up: web: echo broken >&2; exit 3\n  failed (exit 3) after ",
		"  | broken\n",
		"Setup failed for 1 of 3 line(s); the session is made: once fixed, run reeve setup in the worktree.\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if log, _ := os.ReadFile(w.SetupLog("feature/x")); !strings.Contains(string(log), "$ web: echo broken >&2; exit 3\nbroken\n") {
		t.Errorf("log %q", log)
	}
}

// Boundary: a line killed by a signal (Ctrl-C) stops the lines after it; the
// count left to redo holds the earlier failures too.
func TestSetupStopsAtASignal(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir := t.TempDir()
	var out strings.Builder
	runSetup(dir, []config.Line{{Run: "false"}, {Run: "kill -INT $$"}, {Run: "touch after"}}, "", &out)
	if _, err := os.Stat(filepath.Join(dir, "after")); err == nil {
		t.Error("the line after the signal ran")
	}
	if !strings.Contains(out.String(), "Setup stopped: 3 of 3 line(s) didn't finish; run reeve setup in the worktree.\n") {
		t.Errorf("out:\n%s", out.String())
	}
}
