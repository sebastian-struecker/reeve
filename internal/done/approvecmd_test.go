package done

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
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
