package done

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestCommandsSection(t *testing.T) {
	t.Parallel()
	if got := renderReport(reportData{Branch: "fix/y"}); strings.Contains(got, "## Commands") {
		t.Errorf("an empty Commands section is shown:\n%s", got)
	}
	got := renderReport(reportData{Branch: "fix/y", Steps: []Step{{Name: "lint", Status: OK}}, Commands: []string{"commands.test: `x` added on this branch"}})
	checks, commands := strings.Index(got, "## Checks"), strings.Index(got, "## Commands")
	if commands < 0 || commands < checks || !strings.Contains(got, "- commands.test: `x` added") {
		t.Errorf("the Commands section isn't after Checks with its line:\n%s", got)
	}
}

func TestCommandsDiff(t *testing.T) {
	t.Parallel()
	main := config.Commands{Test: config.Lines{{Run: "go test ./..."}, {Dir: "web", Run: "npm test"}}, Audit: config.Lines{{Run: "govulncheck ./..."}}}
	branch := config.Commands{Test: config.Lines{{Run: "go  test ./..."}, {Run: "cargo test"}}, Audit: config.Lines{{Run: "govulncheck ./..."}}}
	// web/ still there: dropping its line holds back the added one.
	want := []string{
		"commands.test: `cargo test` added on this branch (runs once merged: the branch changes main's commands.test)",
		"commands.test: `web: npm test` removed on this branch",
	}
	if got := commandsDiff(main, branch, func(string) bool { return false }); !reflect.DeepEqual(got, want) {
		t.Errorf("commandsDiff:\n got %q\nwant %q", got, want)
	}
	// web/ deleted: the added line ran.
	want[0] = "commands.test: `cargo test` added on this branch"
	if got := commandsDiff(main, branch, func(d string) bool { return d == "web" }); !reflect.DeepEqual(got, want) {
		t.Errorf("commandsDiff, web gone:\n got %q\nwant %q", got, want)
	}
}

func TestTestsDiff(t *testing.T) {
	t.Parallel()
	got := testsDiff([]string{"a", "b"}, []string{"b", "c"})
	want := []string{"tests: `c` added on this branch (counts once merged)", "tests: `a` removed on this branch"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestNotBlockingLines(t *testing.T) {
	t.Parallel()
	steps := []Step{
		{Name: "lint (a)", Status: OK},
		{Name: "audit (b)", Status: OK, MayFail: true},
		{Name: "audit (c)", Status: NotBlocking},
		{Name: "audit (d)", Status: Failed},
	}
	got := notBlockingLines(steps)
	if len(got) != 2 || !strings.HasPrefix(got[0], "audit (b): passed, not blocking (") || !strings.HasPrefix(got[1], "audit (c): failed, not blocking (") {
		t.Errorf("notBlockingLines: %q", got)
	}
}

// Integration: the branch's own config.yaml is read from its worktree.
func TestCommandLinesReadTheBranch(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"reviewers: []\ncommands: {test: go test ./...}\n")
	testenv.Write(t, filepath.Join(r.root, config.ConfigPath), config.VersionLine()+"reviewers: []\n")
	if got := r.commandLines(); !reflect.DeepEqual(got, []string{"commands.test: `go test ./...` removed on this branch"}) {
		t.Fatalf("commandLines: %q", got)
	}
}
