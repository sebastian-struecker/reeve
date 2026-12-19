package flow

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
	"github.com/sebastian-struecker/reeve/internal/providertest"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestHereRefusal(t *testing.T) {
	t.Parallel()
	in := func(branch string) hereFacts {
		return hereFacts{repo: "/r", wt: "/r/.tool/worktrees/x", branch: branch}
	}
	with := func(f hereFacts, edit func(*hereFacts)) hereFacts {
		edit(&f)
		return f
	}
	tests := []struct {
		name string
		f    hereFacts
		want string
	}{
		{"another tool's branch", in("tool/x"), ""},
		{"not set up", with(in("tool/x"), func(f *hereFacts) { f.loadErr = config.ErrNotInitialized }),
			config.ErrNotInitialized.Error() + "; run `reeve init` on main and commit it first"},
		{"a detached HEAD", with(in(""), func(f *hereFacts) { f.branchErr = gitx.ErrDetached }),
			"HEAD is detached; reeve start --here makes the branch checked out here a session"},
		{"main", in("main"), "you are on main; reeve start --here runs on the branch of a worktree, not on main"},
		{"the clone itself", with(in("tool/x"), func(f *hereFacts) { f.wt = "/r" }),
			"/r is the clone itself; reeve start --here runs in a worktree of it. For a session here, reeve start <slug> --type T makes one"},
		{"a session already", with(in("fix/x"), func(f *hereFacts) { f.typ = "fix" }), "branch fix/x is a reeve session already (type fix)"},
		{"reading the type failed", with(in("tool/x"), func(f *hereFacts) { f.typErr = errors.New("git config failed") }), "git config failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := hereRefusal(tt.f)
			if got := fmt.Sprint(err); tt.want == "" && err != nil || tt.want != "" && got != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestStartReportHere(t *testing.T) {
	t.Parallel()
	r := startReportFacts{branch: "tool/x", typ: "feature", wt: "/w", here: true, agent: true}
	if got, want := startReport(r), "Started tool/x (type feature) in /w\n  Keep working here.\n"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// Boundary: git's worktrees, merge base and config, with a worktree and
// branch another tool made and committed on before reeve heard of it.
func TestStartHereAdoptsAnotherToolsWorktree(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{config.ConfigPath: fakeConfig})
	testenv.Write(t, filepath.Join(repo, providertest.SettingsFile), `{"reeve": true}`)
	base := testenv.Git(t, repo, "rev-parse", "main")
	wt := filepath.Join(repo, ".tool", "worktrees", "x")
	testenv.Git(t, repo, "worktree", "add", "-q", "-b", "tool/x", wt)
	testenv.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "the tool's work")
	testenv.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "main moves on")
	w, err := state.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	testenv.Write(t, w.Review("tool/x"), "{}")

	var out bytes.Buffer
	if err := StartHere(StartOptions{Dir: wt, Type: "feature", Stdout: &out}); err != nil {
		t.Fatal(err)
	}
	if want := "Started tool/x (type feature) in " + wt + "\n  Keep working here.\n"; !strings.HasPrefix(out.String(), want) {
		t.Errorf("stdout %q, want it to start %q", out.String(), want)
	}
	if typ, _ := state.GetType(repo, "tool/x"); typ != "feature" {
		t.Errorf("reeve-type %q", typ)
	}
	if got, _ := state.GetBase(repo, "tool/x"); got != base {
		t.Errorf("reeve-base %s, want where it left main, %s", got, base)
	}
	if b, _ := os.ReadFile(filepath.Join(wt, providertest.SettingsFile)); string(b) != `{"reeve": true}` {
		t.Errorf("settings copy %q", b)
	}
	if _, err := os.Stat(w.Review("tool/x")); err == nil {
		t.Error("an earlier session's review is left")
	}
	if err := StartHere(StartOptions{Dir: wt, Type: "feature", Stdout: &out}); err == nil || !strings.Contains(err.Error(), "a reeve session already") {
		t.Errorf("again: %v", err)
	}
}

// Boundary: the file system; a local file the tool wrote in its worktree
// stays as it is.
func TestStartHereKeepsTheToolsOwnSettings(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{config.ConfigPath: fakeConfig})
	testenv.Write(t, filepath.Join(repo, providertest.SettingsFile), `{"reeve": true}`)
	wt := filepath.Join(t.TempDir(), "x")
	testenv.Git(t, repo, "worktree", "add", "-q", "-b", "tool/x", wt)
	testenv.Write(t, filepath.Join(wt, providertest.SettingsFile), `{"tool": true}`)
	if err := StartHere(StartOptions{Dir: wt, Type: "fix", Stdout: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(wt, providertest.SettingsFile)); string(b) != `{"tool": true}` {
		t.Errorf("the tool's settings became %q", b)
	}
}

// Boundary: git merge-base on a branch with no history in common with main;
// nothing is recorded.
func TestStartHereRefusesABranchApartFromMain(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{config.ConfigPath: fakeConfig})
	wt := filepath.Join(t.TempDir(), "x")
	testenv.Git(t, repo, "worktree", "add", "-q", "--detach", wt)
	testenv.Git(t, wt, "checkout", "-q", "--orphan", "tool/apart")
	testenv.Git(t, wt, "commit", "-q", "--allow-empty", "-m", "apart")
	err := StartHere(StartOptions{Dir: wt, Type: "fix", Stdout: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "tool/apart and main share no commit") {
		t.Fatalf("error %v", err)
	}
	if typ, _ := state.GetType(repo, "tool/apart"); typ != "" {
		t.Errorf("reeve-type left: %q", typ)
	}
}
