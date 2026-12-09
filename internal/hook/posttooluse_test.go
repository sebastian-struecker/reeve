package hook

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func readLog(t *testing.T, repo string) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(repo, ".git", "reeve", "hook-errors.log"))
	return string(b)
}

func TestFormatOutcome(t *testing.T) {
	t.Parallel()
	if out := formatOutcome("ui/app.css", "", nil); out.res != nil {
		t.Fatalf("nothing failed: %+v", out)
	}
	out := formatOutcome("ui/app.css", "commands.format_check failed (exit 3)", nil)
	if out.res == nil || out.res.Block != "reeve: the format check on ui/app.css failed. Fix this now:\ncommands.format_check failed (exit 3)" {
		t.Fatalf("a failed format check: %+v", out.res)
	}
}

// A check that can't run or runs too long is logged, not reported to the agent.
func TestFormatResult(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", maxFormatOutput+10)
	for _, tc := range []struct {
		name          string
		code          int
		out           string
		err           error
		report, error string
	}{
		{"passed", 0, "fine", nil, "", ""},
		{"failed", 3, "not-formatted\n", nil, "commands.format_check failed (exit 3): fmt 'a b.txt'\nnot-formatted", ""},
		{"long output", 1, long, nil, strings.Repeat("x", maxFormatOutput) + " …", ""},
		{"timed out", -1, "", runx.ErrTimeout, "", "commands.format_check ran past 1s and was stopped: fmt 'a b.txt'"},
		{"didn't run", -1, "", errors.New("no sh"), "", "commands.format_check: no sh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			report, err := formatResult("fmt 'a b.txt'", time.Second, tc.code, tc.out, tc.err)
			if tc.report == "" && report != "" || !strings.Contains(report, tc.report) {
				t.Errorf("report %q, want %q", report, tc.report)
			}
			if (err == nil) != (tc.error == "") || err != nil && err.Error() != tc.error {
				t.Errorf("error %v, want %q", err, tc.error)
			}
		})
	}
}

// Integration: the format check run by sh on the edited file, from a
// subfolder and in a sibling worktree.
func TestPostToolUseInARepo(t *testing.T) {
	testenv.Integration(t)
	repo := newRepo(t, map[string]string{
		".reeve/config.yaml": goodConfig + "commands:\n  format_check: 'grep -q formatted {file} || { echo not-formatted; exit 3; }'\n",
	})
	edit := func(cwd, file string) *event.Result {
		return run(PostToolUse, payload(t, PostToolUse, cwd, map[string]any{"tool": "Edit", "path": file}))
	}

	f := filepath.Join(repo, "ui", "a b.txt")
	write(t, f, "formatted\n")
	if o := edit(repo, f); o != nil {
		t.Fatalf("formatted file flagged: %+v", o)
	}
	write(t, f, "messy\n")
	if o := edit(filepath.Join(repo, "ui"), f); o == nil || !strings.Contains(o.Block, "format check on ui/a b.txt failed") || !strings.Contains(o.Block, "not-formatted") {
		t.Fatalf("cwd in a subfolder: %+v", o)
	}
	if o := run(PostToolUse, payload(t, PostToolUse, repo, map[string]any{"tool": "Read", "path": f})); o != nil {
		t.Fatalf("Read: %+v", o)
	}

	sibling := filepath.Join(t.TempDir(), "sib")
	git(t, repo, "worktree", "add", "-q", "-b", "feature/sib", sibling)
	file := filepath.Join(sibling, "ui", "app.css")
	write(t, file, ".btn {}\n")
	if o := edit(repo, file); o == nil || !strings.Contains(o.Block, "format check on ui/app.css failed") {
		t.Fatalf("file in a sibling worktree: %+v\nlog: %s", o, readLog(t, repo))
	}
}

// Integration: the check really runs under its limit. A slow one is logged
// and never blocks; the user is told once per session.
func TestFormatCheckTimeout(t *testing.T) {
	testenv.Integration(t)
	repo := newRepo(t, map[string]string{".reeve/config.yaml": goodConfig + "commands:\n  format_check: 'sleep 5'\n"})
	f := filepath.Join(repo, "a.txt")
	write(t, f, "x\n")
	edit := func(session string) *event.Result {
		c := payload(t, PostToolUse, repo, map[string]any{"tool": "Edit", "path": f, "session": session})
		return Run(PostToolUse, Options{FormatTimeout: 100 * time.Millisecond}, func() (*event.Call, error) { return c, nil })
	}
	if o := edit("s1"); o == nil || o.Block != "" || !strings.Contains(o.Message, "ran past 100ms") {
		t.Fatalf("first timeout: %+v", o)
	}
	if o := edit("s1"); o != nil {
		t.Fatalf("the session's next edit: %+v", o)
	}
	if o := edit("s2"); o == nil || o.Message == "" {
		t.Fatalf("first timeout in another session: %+v", o)
	}
	// The warned session skipped its check: two timeouts, not three.
	if log := readLog(t, repo); strings.Count(log, "ran past 100ms and was stopped") != 2 {
		t.Fatalf("timeouts logged: %s", log)
	}
}
