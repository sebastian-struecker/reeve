package sync

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/provider/claude"
	"github.com/sebastian-struecker/reeve/internal/providertest"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// settled is settings with nothing missing.
func settled() *config.Loaded {
	return &config.Loaded{
		Settings: &config.Settings{Config: config.Config{
			Version:   config.Version,
			Providers: []string{"claude"},
			Reviewers: []config.Reviewer{{ID: "r", Run: "review"}},
			Commands:  config.Commands{Test: config.Lines{{Run: "go test ./..."}}, Lint: config.Lines{{Run: "golangci-lint run"}}},
		}},
	}
}

// inStep is a repo with nothing to fix: the block, the plugin enabled
// locally, reeve's git hooks, and settled settings.
func inStep(t *testing.T) (string, *config.Loaded) {
	t.Helper()
	repo := testenv.Repo(t, nil)
	testenv.Write(t, filepath.Join(repo, ".gitignore"), wantBlock)
	testenv.Write(t, filepath.Join(repo, claude.SettingsLocal), `{"enabledPlugins": {"reeve@reeve": true}}`)
	if _, err := InstallGitHooks(repo); err != nil {
		t.Fatal(err)
	}
	return repo, settled()
}

func checkOne(t *testing.T, repo string, l *config.Loaded, want Drift) {
	t.Helper()
	got, err := Check(repo, l)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []Drift{want}) {
		t.Fatalf("drift = %q, want only %q", got, want)
	}
}

// Each provider's plugin off is drift with that tool's own fix.
func TestPluginDrift(t *testing.T) {
	t.Parallel()
	claudeOff := Drift{"the reeve plugin for Claude Code isn't enabled for this repo", "reeve init --plugins"}
	fakeOff := Drift{"the reeve plugin for Fake Tool isn't enabled for this repo", "reeve init --plugins"}
	for _, tc := range []struct {
		name      string
		providers []string
		off       map[string]bool
		want      []Drift
	}{
		{"enabled", []string{"claude"}, map[string]bool{"claude": false}, nil},
		{"claude off", []string{"claude"}, map[string]bool{"claude": true}, []Drift{claudeOff}},
		{"another tool off", []string{providertest.ID}, map[string]bool{providertest.ID: true}, []Drift{fakeOff}},
		{"both off", []string{"claude", providertest.ID}, map[string]bool{"claude": true, providertest.ID: true}, []Drift{claudeOff, fakeOff}},
		{"no provider", nil, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := pluginDrift(tc.providers, tc.off); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHooksDrift(t *testing.T) {
	t.Parallel()
	stale := []Drift{{"reeve's git hooks are missing or out of date in this clone", "reeve init --git-hooks"}}
	none := []Drift{{"this clone has no reeve git hooks, so git doesn't stop a push that skips reeve done or an agent moving main", "reeve init --git-hooks (or reeve init --no-git-hooks to go without)"}}
	for _, tc := range []struct {
		name                     string
		installed, stale, wanted bool
		want                     []Drift
	}{
		{"installed", true, false, true, nil},
		{"one missing or old", true, true, true, stale},
		{"none, wanted", false, false, true, none},
		{"none, opted out or another tool's folder", false, false, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := hooksDrift(tc.installed, tc.stale, tc.wanted); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGitignoreDrift(t *testing.T) {
	t.Parallel()
	need := []string{".claude/settings.local.json"}
	for _, tc := range []struct {
		name string
		plan gitignorePlan
		want []Drift
	}{
		{"in step", gitignorePlan{content: wantBlock, want: wantBlock, exists: true, hasBlock: true}, nil},
		{"no block needed, none there", gitignorePlan{}, nil},
		{"missing", gitignorePlan{want: wantBlock, need: need}, []Drift{{"reeve's .gitignore block is missing",
			"add .claude/settings.local.json to .gitignore (on a branch, then reeve done)"}}},
		{"out of date", gitignorePlan{content: "old", want: wantBlock, exists: true, hasBlock: true, need: need}, []Drift{{"reeve's .gitignore block is out of date",
			"make the block in .gitignore list .claude/settings.local.json (on a branch, then reeve done)"}}},
		{"no longer needed", gitignorePlan{content: wantBlock, exists: true, hasBlock: true}, []Drift{{"reeve's .gitignore block isn't needed: no provider needs its files, or the repo ignores them itself",
			"delete the block from .gitignore (on a branch, then reeve done)"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := gitignoreDrift(tc.plan); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// With a stacks key, test and lint are the stacks' decisions.
func TestRequiredDrift(t *testing.T) {
	t.Parallel()
	needs := func(keys string) []Drift {
		return []Drift{{"reeve needs " + keys + ", not set", "set " + keys + " in .reeve/config.yaml (on a branch, then reeve done)"}}
	}
	for _, tc := range []struct {
		name   string
		change func(*config.Loaded)
		want   []Drift
	}{
		{"all set", func(*config.Loaded) {}, nil},
		{"blank counts as not set", func(l *config.Loaded) { l.Commands.Lint = config.Lines{{Run: "  "}} }, needs("commands.lint")},
		{"none set, joined in order", func(l *config.Loaded) { l.Commands = config.Commands{} }, needs("commands.test, commands.lint")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := settled()
			tc.change(l)
			if got := requiredDrift(l); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// level does nothing any more; at strict the fix says where the breaker went.
func TestLevelDrift(t *testing.T) {
	t.Parallel()
	del := "delete level: from .reeve/config.yaml (on a branch, then reeve done)"
	for _, tc := range []struct {
		level string
		want  []Drift
	}{
		{"", nil},
		{"standard", []Drift{{"level: standard no longer does anything", del}}},
		{"strict", []Drift{{"level: strict no longer does anything", del + "; to keep the breaker, list it with the default reviewer in reviewers: (docs/config.md, Reviewers)"}}},
	} {
		if got := levelDrift(tc.level); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.level, got, tc.want)
		}
	}
}

// No reviewer fails reeve done's reviewers step, so it is drift;
// reviewers: [] turns review off.
func TestReviewerDrift(t *testing.T) {
	t.Parallel()
	want := []Drift{{"no reviewer, so reeve done fails its reviewers step",
		"set reviewers: in .reeve/config.yaml (reeve done lists every option)"}}
	one := []config.Reviewer{{ID: "r", Run: "review"}}
	for _, tc := range []struct {
		name      string
		reviewers []config.Reviewer
		set       bool
		want      []Drift
	}{
		{"a reviewer", one, false, nil},
		{"none", nil, false, want},
		{"reviewers: [] turns review off", nil, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ReviewerDrift(tc.reviewers, tc.set); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// A clean clone has no drift; the parts come in a fixed order, and a
// .gitignore reeve can't plan stops the check with the drift so far.
func TestDecideDrift(t *testing.T) {
	t.Parallel()
	clean := driftFacts{hooksInstalled: true,
		gitignore: gitignorePlan{content: wantBlock, want: wantBlock, exists: true, hasBlock: true}}
	if got, err := decideDrift(settled(), clean); err != nil || len(got) != 0 {
		t.Fatalf("clean: %q, %v", got, err)
	}

	l := settled()
	l.Commands.Lint = nil
	f := clean
	f.pluginOff, f.hooksStale = map[string]bool{"claude": true}, true
	f.gitignore = gitignorePlan{want: wantBlock}
	got, err := decideDrift(l, f)
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for _, d := range got {
		problems = append(problems, d.Problem[:12])
	}
	want := []string{"the reeve pl", "reeve's git ", "reeve's .git", "reeve needs "}
	if !reflect.DeepEqual(problems, want) {
		t.Fatalf("order:\n%q\nwant\n%q", problems, want)
	}

	f.gitignoreErr = errors.New("no end marker")
	if got, err := decideDrift(l, f); err != f.gitignoreErr || len(got) != 2 {
		t.Fatalf("with a broken block: %q, %v", got, err)
	}
}

func TestDriftString(t *testing.T) {
	t.Parallel()
	if got := (Drift{"a", "b"}).String(); got != "a; fix: b" {
		t.Errorf("with a fix: %q", got)
	}
	if got := driftLines([]Drift{{"a", "b"}}, errors.New("x")); !reflect.DeepEqual(got, []string{"a; fix: b", "drift check incomplete: x"}) {
		t.Errorf("lines: %q", got)
	}
}

func TestRequiredCommands(t *testing.T) {
	t.Parallel()
	if got, want := config.RequiredCommands(), []string{"test", "lint"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Boundary: Check reads the plugin's settings, the hooks, git's ignore
// rules and the files of a real clone.
func TestCheckInStepRepo(t *testing.T) {
	testenv.Integration(t)
	repo, l := inStep(t)
	if got, err := Check(repo, l); err != nil || len(got) != 0 {
		t.Fatalf("in step: %q, %v", got, err)
	}
	os.Remove(filepath.Join(repo, claude.SettingsLocal))
	os.Remove(filepath.Join(repo, ".gitignore"))
	got, err := Check(repo, l)
	if err != nil || len(got) != 2 || got[0].Problem != "the reeve plugin for Claude Code isn't enabled for this repo" || got[1].Problem != "reeve's .gitignore block is missing" {
		t.Fatalf("plugin off, no block: %q, %v", got, err)
	}

	// The repo ignores the file itself: no block is needed, so none is drift.
	testenv.Write(t, filepath.Join(repo, claude.SettingsLocal), `{"enabledPlugins": {"reeve@reeve": true}}`)
	testenv.Write(t, filepath.Join(repo, ".gitignore"), ".claude/\n")
	if got, err := Check(repo, l); err != nil || len(got) != 0 {
		t.Fatalf("repo ignores it itself: %q, %v", got, err)
	}
	testenv.Write(t, filepath.Join(repo, ".gitignore"), "# >>> reeve: managed by `reeve init`, removed by `reeve remove` >>>\n")
	if _, err := Check(repo, l); err == nil {
		t.Fatal("a block without its end marker: want an error")
	}
}
