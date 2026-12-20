package done

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/flow"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// signedRepo is a session that deletes old_test.go, with main listing the
// test approver and a bare remote holding main.
func signedRepo(t *testing.T) (dir, bare string) {
	t.Helper()
	cfg := config.VersionLine() + "providers: [claude]\nreviewers: []\ntests: [\"**/*_test.go\"]\ncommands:\n  test: \"true\"\n" +
		"approvers:\n  - {name: homeserver, key: " + state.PublicKeyText(testSigners()[0].Key) + "}\n"
	dir = testenv.Repo(t, map[string]string{".reeve/config.yaml": cfg, "old_test.go": "package app\n"})
	bare = filepath.Join(t.TempDir(), "remote.git")
	testenv.Git(t, dir, "init", "-q", "--bare", bare)
	testenv.Git(t, dir, "remote", "add", "origin", bare)
	testenv.Git(t, dir, "push", "-q", "origin", "main")
	testenv.Git(t, dir, "checkout", "-q", "-b", "feature/x")
	testenv.Git(t, dir, "config", "branch.feature/x.reeve-type", "chore")
	testenv.Git(t, dir, "rm", "-q", "old_test.go")
	testenv.Git(t, dir, "commit", "-q", "-m", "drop the old test")
	return dir, bare
}

// doneSynced runs reeve done as the CLI does: main synced first.
func doneSynced(t *testing.T, dir string, d deps, until time.Time) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := Run(Options{Dir: dir, Stdout: &out, Stderr: &out, SyncMain: flow.SyncMain, ApprovalUntil: until, deps: d})
	return code, out.String()
}

// approveSignedPending signs what reeve pending --json shows, as an approver
// service would, and keeps it with reeve approve --signed.
func approveSignedPending(t *testing.T, dir string) {
	t.Helper()
	var view bytes.Buffer
	if err := Pending(PendingOptions{Dir: dir, Branch: "feature/x", JSON: true, Stdout: &view}); err != nil {
		t.Fatal(err)
	}
	st, err := state.StatementToSign(view.Bytes(), time.Now(), time.Hour)
	if err != nil {
		t.Fatalf("%v\n%s", err, view.String())
	}
	env, err := json.Marshal(state.Sign(testApprover, st, "homeserver"))
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "envelope.json")
	testenv.Write(t, file, string(env))
	var out bytes.Buffer
	if code, err := Approve(ApproveOptions{Dir: dir, Branch: "feature/x", Signed: file, Stdout: &out, Now: time.Now}); code != ExitOK || err != nil {
		t.Fatalf("approve --signed: %d %v\n%s", code, err, out.String())
	}
}

// Boundary: git (rebase, fetch, push to a bare remote). A signed approval
// delivered while an agent's reeve done waits pushes in the same run.
func TestSignedApprovalDuringTheWait(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir, bare := signedRepo(t)
	clock := newFakeClock()
	sleeps := 0
	d := deps{now: clock.now, sleep: func(dur time.Duration) {
		clock.sleep(dur)
		if sleeps++; sleeps == 2 {
			approveSignedPending(t, dir)
		}
	}}
	code, out := doneSynced(t, dir, d, clock.now().Add(5*time.Minute))
	if code != ExitOK || !strings.Contains(out, "pushed feature/x to origin") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if testenv.Git(t, bare, "rev-parse", "feature/x") != testenv.Git(t, dir, "rev-parse", "HEAD") {
		t.Error("not pushed")
	}
	if report := readReport(t, dir); !strings.Contains(report, "old_test.go: approved by homeserver at ") {
		t.Errorf("report:\n%s", report)
	}
}

// Boundary: git rebase. The approval holds for the deletion as main has the
// file, so a rebase onto a main that moved keeps it; main changing the file
// asks again.
func TestSignedApprovalAcrossARebase(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir, _ := signedRepo(t)
	if code, out := doneSynced(t, dir, deps{}, time.Time{}); code != ExitNeedsYou {
		t.Fatalf("exit %d\n%s", code, out)
	}
	approveSignedPending(t, dir)
	moveMain(t, dir, "m.txt", "m\n")
	code, out := doneSynced(t, dir, deps{}, time.Time{})
	if code != ExitOK || !strings.Contains(out, "rebase on main") || !strings.Contains(out, "approved by you") {
		t.Fatalf("after main moved: exit %d\n%s", code, out)
	}

	dir, _ = signedRepo(t)
	doneSynced(t, dir, deps{}, time.Time{})
	approveSignedPending(t, dir)
	moveMain(t, dir, "old_test.go", "package app // changed on main\n")
	rebaseKeepingTheDelete(t, dir)
	if code, out := doneSynced(t, dir, deps{}, time.Time{}); code != ExitNeedsYou || !strings.Contains(out, "needs your approval") {
		t.Fatalf("main changed the approved file: exit %d\n%s", code, out)
	}
}

// Boundary: git fetch. A main that isn't the remote's could list the
// agent's own key, so its signed approvals are left out, with a note.
func TestSignedApprovalNeedsTheRemotesMain(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir, _ := signedRepo(t)
	doneSynced(t, dir, deps{}, time.Time{})
	approveSignedPending(t, dir)
	testenv.Git(t, dir, "checkout", "-q", "main")
	testenv.Write(t, filepath.Join(dir, "local.txt"), "ahead of origin\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "main ahead of the remote")
	testenv.Git(t, dir, "checkout", "-q", "feature/x")
	code, out := doneSynced(t, dir, deps{}, time.Time{})
	if code != ExitNeedsYou || !strings.Contains(out, "needs your approval") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if report := readReport(t, dir); !strings.Contains(report, "signed approvals left out") {
		t.Errorf("no note:\n%s", report)
	}
}

// Boundary: git. Signed approvals count only for the main the sync
// fetched: a main read that isn't it, however the sync went, leaves them out.
func TestSignedApprovalNeedsTheFetchedMain(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir, _ := signedRepo(t)
	doneSynced(t, dir, deps{}, time.Time{})
	approveSignedPending(t, dir)
	other := func(string) (string, bool, string) { return "", true, strings.Repeat("0", 40) }
	var out bytes.Buffer
	if code := Run(Options{Dir: dir, Stdout: &out, Stderr: &out, SyncMain: other}); code != ExitNeedsYou {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
	if report := readReport(t, dir); !strings.Contains(report, "signed approvals left out") {
		t.Errorf("no note:\n%s", report)
	}
}

// moveMain commits path on main, on the remote too, as a merge there would.
func moveMain(t *testing.T, dir, path, content string) {
	t.Helper()
	testenv.Git(t, dir, "checkout", "-q", "main")
	testenv.Write(t, filepath.Join(dir, path), content)
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "main moves")
	testenv.Git(t, dir, "push", "-q", "origin", "main")
	testenv.Git(t, dir, "checkout", "-q", "feature/x")
}

// rebaseKeepingTheDelete rebases feature/x onto main, still deleting
// old_test.go, which main changed.
func rebaseKeepingTheDelete(t *testing.T, dir string) {
	t.Helper()
	testenv.Git(t, dir, "reset", "-q", "--hard", "main")
	testenv.Git(t, dir, "rm", "-q", "old_test.go")
	testenv.Git(t, dir, "commit", "-q", "-m", "drop the old test")
}

func readReport(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, ".git", "reeve", "report-feature__x.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
