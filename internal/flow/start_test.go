package flow

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/providertest"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestSanitisedPathsAndSlug(t *testing.T) {
	t.Parallel()
	if got := WorktreePath("/r/app", "x"); got != "/r/app-worktrees/x" {
		t.Fatalf("WorktreePath = %q", got)
	}
	if got := BranchName("fix", "x"); got != "fix/x" {
		t.Fatalf("BranchName = %q", got)
	}
}

func TestArgsRefusal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, typ, slug, want string
	}{
		{"a type and a slug", "fix", "login", ""},
		{"an unknown type names the types", "bug", "login", "usage: --type must be one of feature|fix|chore"},
		{"no slug", "fix", "", `usage: slug "" must be one path segment, not starting with . or -`},
		{"a slash makes two folders", "fix", "a/b", `usage: slug "a/b" must be one path segment`},
		{"a backslash too", "fix", `a\b`, "must be one path segment"},
		{"a leading dot", "fix", ".x", "not starting with . or -"},
		{"a leading dash", "fix", "-x", "not starting with . or -"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := argsRefusal(tt.typ, tt.slug)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if !errors.Is(err, ErrUsage) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestStartRefusal(t *testing.T) {
	t.Parallel()
	notInit := fmt.Errorf("%w: main has no .reeve/config.yaml", config.ErrNotInitialized)
	broken := errors.New("bad yaml")
	tests := []struct {
		name string
		f    startFacts
		want string
	}{
		{"a free slug", startFacts{slug: "x", wt: "/r-worktrees/x"}, ""},
		{"not set up says how", startFacts{loadErr: notInit}, notInit.Error() + "; run `reeve init` on main and commit it first"},
		{"set up but not committed says only how to commit", startFacts{loadErr: config.ErrNotOnMain}, config.ErrNotOnMain.Error()},
		{"a config that doesn't load", startFacts{loadErr: broken}, "bad yaml"},
		{"the slug is taken by any type", startFacts{slug: "x", taken: "chore/x"}, `a session "x" exists already (branch chore/x); pick another slug`},
		{"the worktree folder exists", startFacts{slug: "x", wt: "/r-worktrees/x", wtPresent: true}, "/r-worktrees/x exists already; pick another slug"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := startRefusal(tt.f)
			if got := fmt.Sprint(err); tt.want == "" && err != nil || tt.want != "" && got != tt.want {
				t.Errorf("got %v, want %q", err, tt.want)
			}
		})
	}
}

func TestStartReport(t *testing.T) {
	t.Parallel()
	base := startReportFacts{branch: "fix/x", typ: "fix", wt: "/w/x"}
	hooks := base
	hooks.hooksMissing = true
	refreshed := base
	refreshed.hooksRefreshed = true
	failed := base
	failed.refreshErr = errors.New("permission denied")
	failed.hooksRefreshed, failed.hooksMissing = true, true
	synced := base
	synced.synced = "main updated to origin's main (abc1234)"
	tests := []struct {
		name string
		r    startReportFacts
		out  string
	}{
		{"the session and how to go there", base, "Started fix/x (type fix) in /w/x\n  cd /w/x\n"},
		{"missing git hooks", hooks,
			"Started fix/x (type fix) in /w/x\n  cd /w/x\nreeve's git hooks are missing in this clone, so git won't stop a push that skips reeve done or an agent moving main: reeve init --git-hooks adds them.\n"},
		{"an older reeve's hooks updated", refreshed,
			"Started fix/x (type fix) in /w/x\n  cd /w/x\nUpdated reeve's git hooks in this clone to this reeve's.\n"},
		{"main moved first", synced,
			"main updated to origin's main (abc1234)\nStarted fix/x (type fix) in /w/x\n  cd /w/x\n"},
		{"updating them failed", failed,
			"Started fix/x (type fix) in /w/x\n  cd /w/x\nreeve couldn't update its git hooks in this clone (permission denied): reeve init --git-hooks updates them.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := startReport(tt.r); got != tt.out {
				t.Errorf("got  %q\nwant %q", got, tt.out)
			}
		})
	}
}

func TestLaunchLines(t *testing.T) {
	t.Parallel()
	claude, _ := provider.Get("claude")
	fake, _ := provider.Get(providertest.ID)
	tests := []struct {
		name string
		ps   []*provider.Provider
		want []string
	}{
		{"no provider: just the cd", nil, []string{"cd /w"}},
		{"one: cd and its launch", []*provider.Provider{claude}, []string{"cd /w && claude"}},
		{"several: a line each, named", []*provider.Provider{claude, fake},
			[]string{"cd /w && claude    (Claude Code)", "cd /w && faketool    (Fake Tool)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := launchLines("/w", tt.ps); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMoveInLines(t *testing.T) {
	t.Parallel()
	claude, _ := provider.Get("claude")
	fake, _ := provider.Get(providertest.ID)
	bare := &provider.Provider{Name: "Bare"}
	tests := []struct {
		name string
		ps   []*provider.Provider
		want []string
	}{
		{"no provider: work there", nil, []string{"Run every command in /w (cd there first), and work only there."}},
		{"claude: its EnterWorktree tool", []*provider.Provider{claude},
			[]string{"If this session is still in another worktree, leave it with the ExitWorktree tool (`action: keep`), loading it with ToolSearch first if it is deferred. Switch this session into the worktree with the EnterWorktree tool (`path: /w`); if it is deferred, load it with ToolSearch first. If it refuses, run every command in /w (cd there first). Work only there."}},
		{"a tool that can't move: work there", []*provider.Provider{bare}, []string{"Run every command in /w (cd there first), and work only there."}},
		{"several: a line each, named", []*provider.Provider{fake, bare},
			[]string{"Run faketool's chdir /w, and work only there.    (Fake Tool)", "Run every command in /w (cd there first), and work only there.    (Bare)"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := moveInLines("/w", tt.ps); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOwnTools(t *testing.T) {
	t.Parallel()
	a, b := &provider.Provider{ID: "a"}, &provider.Provider{ID: "b"}
	tests := []struct {
		name string
		ids  []string
		want []*provider.Provider
	}{
		{"the agent's tool is listed: only it", []string{"b"}, []*provider.Provider{b}},
		{"nothing named the tool: all", nil, []*provider.Provider{a, b}},
		{"the named tool isn't listed: all", []string{"c"}, []*provider.Provider{a, b}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ownTools([]*provider.Provider{a, b}, tt.ids); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStartReportForAnAgent(t *testing.T) {
	t.Parallel()
	claude, _ := provider.Get("claude")
	r := startReportFacts{branch: "fix/x", typ: "fix", wt: "/w", providers: []*provider.Provider{claude}}
	if got := startReport(r); !strings.Contains(got, "  cd /w && claude\n") {
		t.Errorf("a human is told to launch the agent:\n%s", got)
	}
	r.agent = true
	got := startReport(r)
	if strings.Contains(got, "cd /w && claude") || !strings.Contains(got, " Switch this session into the worktree with the EnterWorktree tool (`path: /w`)") {
		t.Errorf("an agent is told to move in, not to launch another:\n%s", got)
	}
}

func startIn(t *testing.T, repo, slug, typ string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := Start(StartOptions{Dir: repo, Slug: slug, Type: typ, Stdout: &out})
	return out.String(), err
}

// Boundary: git's worktrees, branches and config, and the provider's local
// file copied into the worktree.
func TestStartBranchesFromMain(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{config.ConfigPath: fakeConfig})
	testenv.Write(t, filepath.Join(repo, providertest.SettingsFile), `{"reeve": true}`)
	testenv.Git(t, repo, "checkout", "-q", "-b", "other")
	testenv.Git(t, repo, "commit", "-q", "--allow-empty", "-m", "other")
	w, err := state.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	earlier := []string{w.Review("fix/x"), w.Answers("fix/x"), w.Passed("fix/x"), w.Outcome("fix/x")}
	for _, f := range earlier {
		testenv.Write(t, f, "{}")
	}
	out, err := startIn(t, repo, "x", "fix")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range earlier {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("an earlier session's %s is left", filepath.Base(f))
		}
	}
	wt := WorktreePath(repo, "x")
	if !strings.Contains(out, "Started fix/x (type fix) in "+wt+"\n  cd "+wt+" && faketool\n") {
		t.Errorf("stdout %q", out)
	}
	if got, want := testenv.Git(t, wt, "rev-parse", "HEAD"), testenv.Git(t, repo, "rev-parse", "main"); got != want {
		t.Errorf("HEAD %s, main %s", got, want)
	}
	if got := testenv.Git(t, wt, "branch", "--show-current"); got != "fix/x" {
		t.Errorf("checked out %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(wt, providertest.SettingsFile)); string(b) != `{"reeve": true}` {
		t.Errorf("settings copy %q", b)
	}
	if typ, _ := state.GetType(repo, "fix/x"); typ != "fix" {
		t.Errorf("reeve-type %q", typ)
	}
	if got := testenv.Git(t, repo, "config", "--get-regexp", `^branch\.fix/x\.`); strings.Contains(got, ".merge") {
		t.Errorf("an upstream: %s", got)
	}
}

// Boundary: git refuses to record the session (a stale config lock), after
// the worktree and branch exist.
func TestStartRollsBack(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{config.ConfigPath: fakeConfig})
	testenv.Write(t, filepath.Join(repo, ".git/config.lock"), "stale")
	if _, err := startIn(t, repo, "broken", "fix"); err == nil || !strings.Contains(err.Error(), "the new worktree and branch were removed again") {
		t.Fatalf("error %v", err)
	}
	os.Remove(filepath.Join(repo, ".git/config.lock"))
	if _, err := os.Stat(filepath.Dir(WorktreePath(repo, "broken"))); err == nil {
		t.Error("the worktrees folder is left")
	}
	if got := testenv.Git(t, repo, "branch", "--list", "fix/broken"); got != "" {
		t.Errorf("branch left: %q", got)
	}
	if typ, _ := state.GetType(repo, "fix/broken"); typ != "" {
		t.Errorf("reeve-type left: %q", typ)
	}
	if got := testenv.Git(t, repo, "worktree", "list"); strings.Contains(got, "broken") {
		t.Errorf("worktree left: %s", got)
	}
}
