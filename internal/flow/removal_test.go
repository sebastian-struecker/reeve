package flow

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/providertest"
	"github.com/sebastian-struecker/reeve/internal/state"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: git's branch and its status of .reeve/.
func TestCheckRemovable(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, map[string]string{".reeve/config.yaml": fakeConfig})
	if err := checkRemovable(repo); err != nil {
		t.Fatalf("a clean reeve repo on main: %v", err)
	}
	testenv.Write(t, filepath.Join(repo, ".reeve/notes.txt"), "mine\n")
	if err := checkRemovable(repo); err == nil || !strings.Contains(err.Error(), ".reeve/notes.txt") {
		t.Errorf("an untracked file in .reeve/: %v", err)
	}
	os.Remove(filepath.Join(repo, ".reeve/notes.txt"))
	testenv.Git(t, repo, "checkout", "-q", "-b", "other")
	if err := checkRemovable(repo); err == nil || !strings.Contains(err.Error(), "switch to main") {
		t.Errorf("off main: %v", err)
	}
	if err := checkRemovable(testenv.Repo(t, nil)); err == nil {
		t.Error("no reeve on main: no error")
	}
}

// Boundary: sessions read from git's branches and config.
func TestCleanSessions(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, map[string]string{".reeve/config.yaml": fakeConfig})
	var out bytes.Buffer
	if nothing, err := cleanSessions(repo, &out); err != nil || nothing != "Nothing removed." {
		t.Fatalf("no sessions: %q, %v", nothing, err)
	}
	testenv.Git(t, repo, "checkout", "-q", "-b", "feature/x")
	testenv.Write(t, filepath.Join(repo, "work.txt"), "w\n")
	testenv.Git(t, repo, "add", "-A")
	testenv.Git(t, repo, "commit", "-q", "-m", "work")
	testenv.Git(t, repo, "checkout", "-q", "main")
	testenv.Git(t, repo, "config", "branch.feature/x.reeve-type", "feature")
	_, err := cleanSessions(repo, &out)
	if err == nil || !strings.Contains(err.Error(), "feature/x (unmerged: it has no reeve-base, the commit reeve start branched from)") {
		t.Errorf("an unmerged session: %v", err)
	}
}

func TestNothingRemoved(t *testing.T) {
	t.Parallel()
	if got := nothingRemoved(0); got != "Nothing removed." {
		t.Errorf("0: %q", got)
	}
	if got := nothingRemoved(1); got != "Nothing else removed (1 merged session cleaned above)." {
		t.Errorf("1: %q", got)
	}
	if got := nothingRemoved(2); !strings.Contains(got, "2 merged sessions") {
		t.Errorf("2: %q", got)
	}
}

func TestOpenSessionsError(t *testing.T) {
	t.Parallel()
	err := openSessionsError([]state.Session{
		{Branch: "fix/a", NotMerged: "merging it into main would change a.go"},
		{Branch: "chore/b", Merged: true},
	}, "Nothing removed.")
	msg := err.Error()
	for _, want := range []string{
		"\n  fix/a (unmerged: merging it into main would change a.go)",
		"\n  chore/b (merged, but its worktree has changes or ignored files)",
		"\n    if main has its work (its pull request merged a newer version), delete it yourself: git branch -D fix/a",
		"\nNothing removed.",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in:\n%s", want, msg)
		}
	}
}

func TestOpenReason(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		s    state.Session
		want string
	}{
		{"merged", state.Session{Merged: true}, "merged, but its worktree has changes or ignored files"},
		{"no reason", state.Session{}, "unmerged"},
		{"a reason", state.Session{NotMerged: "it changes no file"}, "unmerged: it changes no file"},
		{"remote branch gone", state.Session{Gone: true, NotMerged: "merging it into main conflicts in a.go"},
			"its remote branch is gone, but it isn't merged: merging it into main conflicts in a.go"},
		{"remote branch gone, no reason", state.Session{Gone: true}, "its remote branch is gone, but it isn't merged"},
	} {
		if got := openReason(tc.s); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

// Boundary: the providers' local files on disk.
func TestSetUpPlugins(t *testing.T) {
	testenv.Integration(t)
	ids := func(ps []*provider.Provider) []string {
		var out []string
		for _, p := range ps {
			out = append(out, p.ID)
		}
		return out
	}
	repo := testenv.Repo(t, nil)
	if got := ids(setUpPlugins(repo, nil)); slices.Contains(got, providertest.ID) {
		t.Errorf("nothing set up: %v", got)
	}
	if got := ids(setUpPlugins(repo, []string{providertest.ID})); !slices.Contains(got, providertest.ID) {
		t.Errorf("configured: %v", got)
	}
	testenv.Write(t, filepath.Join(repo, providertest.SettingsFile), "{}\n")
	if got := ids(setUpPlugins(repo, nil)); !slices.Contains(got, providertest.ID) {
		t.Errorf("its local file left: %v", got)
	}
}

// Boundary: the repo's config, .gitignore and reeve keys.
func TestPlanRemoval(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, map[string]string{".reeve/config.yaml": fakeConfig})
	testenv.Git(t, repo, "config", "branch.fix/a.reeve-type", "fix")
	if _, err := reevesync.UpdateGitignore(repo, []string{providertest.ID}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	p, err := planRemoval(repo)
	if err != nil {
		t.Fatal(err)
	}
	w, _ := state.Open(repo)
	if p.rec != nil || !p.hasBlock || p.hasHooks || !slices.Equal(p.branches, []string{"fix/a"}) || p.workDir != w.Dir {
		t.Errorf("plan %+v", p)
	}
	if len(p.plugins) != 1 || p.plugins[0].ID != providertest.ID {
		t.Errorf("plugins %v", p.plugins)
	}
}

func TestRemovalPrint(t *testing.T) {
	t.Parallel()
	fake, _ := provider.Get(providertest.ID)
	var b bytes.Buffer
	(&removal{plugins: []*provider.Provider{fake}, hasBlock: true, hasHooks: true, branches: []string{"a"}, workDir: "/w"}).print(&b)
	for _, want := range []string{"the Fake Tool plugin", "reeve's block in .gitignore", "reeve's git hooks", "for 1 branch in", "/w  (working files"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in:\n%s", want, b.String())
		}
	}
	b.Reset()
	(&removal{workDir: "/w"}).print(&b)
	for _, absent := range []string{"plugin for this repo", ".gitignore", "git hooks", "reeve's keys"} {
		if strings.Contains(b.String(), absent) {
			t.Errorf("has %q though there is none:\n%s", absent, b.String())
		}
	}
}

// Boundary: the files, git config and work dir remove deletes.
func TestRemovalApply(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, map[string]string{".reeve/config.yaml": fakeConfig})
	testenv.Git(t, repo, "config", "branch.fix/a.reeve-type", "fix")
	testenv.Git(t, repo, "config", "branch.fix/a.reeve-base", "abc")
	if _, err := reevesync.UpdateGitignore(repo, []string{providertest.ID}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := (providertest.Driver{}).Install(repo, ""); err != nil {
		t.Fatal(err)
	}
	w, err := state.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Ensure(); err != nil {
		t.Fatal(err)
	}
	fake, _ := provider.Get(providertest.ID)
	p := &removal{rec: &initRecord{Created: []string{providertest.SettingsFile, ".faketool", ".gitignore"}}, plugins: []*provider.Provider{fake}, hasBlock: true, branches: []string{"fix/a"}, workDir: w.Dir}
	if err := p.apply(repo); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{filepath.Join(repo, ".reeve"), filepath.Join(repo, ".faketool"), filepath.Join(repo, ".gitignore"), w.Dir} {
		if _, err := os.Lstat(gone); err == nil {
			t.Errorf("%s is left", gone)
		}
	}
	if keys, _ := state.ReeveBranches(repo); len(keys) > 0 {
		t.Errorf("reeve keys left for %v", keys)
	}
}

// Boundary: whether git tracks a local file.
func TestRemovalOwnsLocal(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, map[string]string{"tracked.json": "{}\n"})
	testenv.Write(t, filepath.Join(repo, "untracked.json"), "{}\n")
	byRecord := (&removal{rec: &initRecord{Created: []string{"tracked.json"}}}).ownsLocal(repo)
	if !byRecord("tracked.json") || byRecord("untracked.json") {
		t.Error("with a record, it decides")
	}
	byGit := (&removal{}).ownsLocal(repo)
	if byGit("tracked.json") || !byGit("untracked.json") {
		t.Error("without a record, an untracked file is reeve's")
	}
}

func TestRemovalAddCommand(t *testing.T) {
	t.Parallel()
	if got := (&removal{}).addCommand(); got != "git add -A .reeve" {
		t.Errorf("no block: %q", got)
	}
	if got := (&removal{hasBlock: true}).addCommand(); got != "git add -A .reeve .gitignore" {
		t.Errorf("block: %q", got)
	}
}

// Boundary: git's ignore rules and tracked files.
func TestWarnUnignoredLocals(t *testing.T) {
	testenv.Integration(t)
	fake, _ := provider.Get(providertest.ID)
	plugins := []*provider.Provider{fake}
	warn := func(repo string) string {
		var b bytes.Buffer
		if err := warnUnignoredLocals(repo, plugins, &b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	repo := testenv.Repo(t, nil)
	if got := warn(repo); got != "" {
		t.Errorf("no local file: %q", got)
	}
	testenv.Write(t, filepath.Join(repo, providertest.SettingsFile), `{"mine": 1}`)
	if got := warn(repo); !strings.Contains(got, "kept "+providertest.SettingsFile) {
		t.Errorf("left, not ignored: %q", got)
	}
	testenv.Write(t, filepath.Join(repo, ".gitignore"), "/.faketool/\n")
	if got := warn(repo); got != "" {
		t.Errorf("ignored: %q", got)
	}
	tracked := testenv.Repo(t, map[string]string{providertest.SettingsFile: "{}\n"})
	if got := warn(tracked); got != "" {
		t.Errorf("tracked: %q", got)
	}
}
