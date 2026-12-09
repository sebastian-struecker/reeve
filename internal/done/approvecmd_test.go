package done

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: git, for the repo and its current branch, and the files under
// .git/reeve/ that reeve approve reads and writes.
func TestApproveCommand(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	w := mustWork(t, dir)
	tip := testenv.Git(t, dir, "rev-parse", "HEAD")
	if err := writePending(w, "feature/x", pendingFile{Head: "old", Items: pendingItems(oneAsk, nil, nil, nil, true)}); err != nil {
		t.Fatal(err)
	}
	approve0 := func() error {
		_, err := Approve(ApproveOptions{Dir: dir, Stdin: strings.NewReader("y\n"), Stdout: &bytes.Buffer{}, TTY: true, Now: newFakeClock().now})
		return err
	}
	if err := approve0(); err == nil || !strings.Contains(err.Error(), "but the branch is at") {
		t.Fatalf("a pending file from another commit: %v", err)
	}
	if err := writePending(w, "feature/x", pendingFile{Head: tip, Items: pendingItems(oneAsk, []string{"a_test.go"}, nil, nil, true)}); err != nil {
		t.Fatal(err)
	}
	approve := func(o ApproveOptions) (int, string, error) {
		var out bytes.Buffer
		o.Stdout, o.Now = &out, newFakeClock().now
		if o.Stdin == nil {
			o.Stdin = strings.NewReader("")
		}
		code, err := Approve(o)
		return code, out.String(), err
	}

	if _, _, err := approve(ApproveOptions{Dir: dir}); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("no terminal: %v", err)
	}
	code, out, err := approve(ApproveOptions{Dir: dir, TTY: true, Stdin: strings.NewReader("n\n")})
	if code != ExitFail || err != nil || !strings.Contains(out, "Not approved") {
		t.Errorf("no: %d %v\n%s", code, err, out)
	}
	if got, _ := loadApprovals(w, "feature/x"); got != nil {
		t.Fatalf("a no kept %+v", got)
	}

	// From main, naming the branch.
	testenv.Git(t, dir, "checkout", "-q", "main")
	if _, _, err := approve(ApproveOptions{Dir: dir, TTY: true}); err == nil || !strings.Contains(err.Error(), "reeve approve <branch>") {
		t.Errorf("on main, no branch: %v", err)
	}
	code, out, err = approve(ApproveOptions{Dir: dir, Branch: "feature/x", TTY: true, Stdin: strings.NewReader("y\n")})
	want := "Approve the change to Makefile and deleting 1 test file on feature/x? [y/N] "
	if code != ExitOK || err != nil || !strings.Contains(out, want) || !strings.Contains(out, "Approved 2 items.") {
		t.Fatalf("yes: %d %v\n%s", code, err, out)
	}
	if got, _ := loadApprovals(w, "feature/x"); len(got) != 2 || got[0].When != "2026-01-02 03:04" {
		t.Errorf("approvals %+v", got)
	}
	if code, out, err = approve(ApproveOptions{Dir: dir, Branch: "feature/x"}); code != ExitOK || err != nil || out != "Nothing on feature/x waits for your approval.\n" {
		t.Errorf("again: %d %v %q", code, err, out)
	}
}

// Boundary: main's files read with git. A test file main has can be
// approved before the agent deletes it; anything else is refused.
func TestApproveTestDeletes(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir := testenv.Repo(t, map[string]string{
		config.ConfigPath: config.VersionLine() + "providers: [claude]\nreviewers: []\ntests: ['**/*_test.go']\n",
		"a_test.go":       "package a\n",
		"a.go":            "package a\n",
	})
	testenv.Git(t, dir, "branch", "fix/y")
	approve := func(paths ...string) (int, string, error) {
		var out bytes.Buffer
		code, err := Approve(ApproveOptions{Dir: dir, Branch: "fix/y", TestDeletes: paths, TTY: true,
			Stdin: strings.NewReader("y\n"), Stdout: &out, Now: newFakeClock().now})
		return code, out.String(), err
	}
	for _, tc := range []struct{ path, err string }{
		{"a.go", "isn't a test file by main's tests: globs"},
		{"gone_test.go", "isn't a file on main"},
	} {
		if _, _, err := approve(tc.path); err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%s: %v", tc.path, err)
		}
	}
	code, out, err := approve("./a_test.go")
	if code != ExitOK || err != nil || !strings.Contains(out, "Test files main has that fix/y may delete") ||
		!strings.Contains(out, "Approve deleting 1 test file on fix/y? [y/N]") {
		t.Fatalf("%d %v\n%s", code, err, out)
	}
	approved, _ := loadApprovals(mustWork(t, dir), "fix/y")
	if len(approved) != 1 || approved[0].Key != state.TestDeleteKey("a_test.go", []byte("package a\n")) {
		t.Errorf("approvals %+v", approved)
	}
	if _, out, _ = approve("a_test.go"); !strings.Contains(out, "Nothing on fix/y waits") {
		t.Errorf("again: %s", out)
	}
}
