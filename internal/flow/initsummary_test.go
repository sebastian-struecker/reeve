package flow

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/providertest"
	"github.com/sebastian-struecker/reeve/internal/stacks"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
)

func TestInitRefusal(t *testing.T) {
	t.Parallel()
	notInit := fmt.Errorf("%w: main has no .reeve/config.yaml", config.ErrNotInitialized)
	broken := errors.New("config.yaml: bad yaml")
	tests := []struct {
		name string
		f    refusalFacts
		want string // "" for no refusal
	}{
		{"a first init on main", refusalFacts{branch: "main", initErr: notInit}, ""},
		{"off main", refusalFacts{branch: "fix/x", initErr: notInit},
			"reeve init writes the first .reeve/ for main, and you commit it there yourself; switch to main first (you are on fix/x)"},
		{"a detached HEAD", refusalFacts{branchErr: errors.New("detached"), initErr: notInit},
			"switch to main first (you are on a detached HEAD)"},
		{"already set up", refusalFacts{branch: "main"},
			"reeve is already set up in this repo (main has .reeve/config.yaml); reeve check shows what this clone is missing"},
		{"main has no commits", refusalFacts{branch: "main", initErr: fmt.Errorf("x: %w", gitx.ErrNoRef)},
			"main has no commits yet; make the first one (git commit --allow-empty -m"},
		{"a config that doesn't load", refusalFacts{branch: "main", initErr: broken}, broken.Error()},
		{"an uncommitted config from an earlier init", refusalFacts{branch: "main", initErr: notInit, uncommitted: []string{config.ConfigPath}},
			".reeve/config.yaml exists but is uncommitted (from an earlier reeve init?); commit it on main, or delete .reeve/ and run reeve init again"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := initRefusal(tt.f)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v\nwant %q", err, tt.want)
			}
		})
	}
}

func TestHooksPathNote(t *testing.T) {
	t.Parallel()
	husky := fmt.Errorf("%w (.husky)", reevesync.ErrHooksPath)
	other := errors.New("disk full")
	tests := []struct {
		name     string
		err      error
		asked    bool
		wantNote string
		wantErr  error
	}{
		{"installed", nil, false, "", nil},
		{"another tool's hooks folder on a first init is a note", husky, false, "\nNo reeve git hooks: " + husky.Error() + ".", nil},
		{"another tool's hooks folder fails --git-hooks", husky, true, "", husky},
		{"any other failure fails", other, false, "", other},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			note, err := hooksPathNote(tt.err, tt.asked)
			if note != tt.wantNote || err != tt.wantErr {
				t.Errorf("got %q, %v; want %q, %v", note, err, tt.wantNote, tt.wantErr)
			}
		})
	}
}

func TestInitSummary(t *testing.T) {
	t.Parallel()
	fake, _ := provider.Get(providertest.ID)
	goStack := &stacks.Stack{ID: "go"}
	recs := []stacks.Recognition{{Key: "go", Stack: goStack, File: "go.mod"}, {Key: "go@api", Stack: goStack, Dir: "api", File: "api/go.mod"}}
	tests := []struct {
		name    string
		r       initReport
		want    []string // in this order
		without []string
	}{
		{"set up, the stacks and tests, then the commands to set, then the commit",
			initReport{stacks: recs, tests: []string{"**/*_test.go"}, providers: []*provider.Provider{fake}},
			[]string{"reeve is set up in this repo.", "  stacks   go (go.mod), go@api (api/go.mod)\n", "  tests    **/*_test.go\n",
				"\nBefore your first reeve done:\n  - set commands: test and lint in .reeve/config.yaml: have your agent draft them with reeve commands (the plugin's setup skill), or write them yourself; without them reeve done skips those checks\n",
				"\nCommit this on main yourself (reeve never commits):"},
			nil},
		{"no stack and no plugin", initReport{},
			[]string{"  tests    no test files recognised; list their globs under tests: in .reeve/config.yaml\n", "  - set commands: test and lint in .reeve/config.yaml: have your agent draft them with reeve commands, or"},
			[]string{"  stacks", "the plugin's setup skill"}},
		{"with a provider's reviewers, only the commands are left", initReport{chosen: []string{providertest.ID}, providers: []*provider.Provider{fake}},
			[]string{"Before your first reeve done:\n  - set commands: test and lint"},
			[]string{"set reviewers:"}},
		{"the commit adds .gitignore only with reeve's block", initReport{hasBlock: true, chosen: []string{providertest.ID}, providers: []*provider.Provider{fake}},
			[]string{"  .gitignore  reeve's block ignores " + providertest.SettingsFile, "  git add .reeve .gitignore && git commit -m"},
			nil},
		{"without a block the commit adds .reeve alone", initReport{},
			[]string{"  git add .reeve && git commit -m"},
			[]string{".gitignore"}},
		{"a plugin names its local files and drops the hint", initReport{providers: []*provider.Provider{fake}},
			[]string{"  plugin   enabled for this repo only (fake: " + providertest.SettingsFile + ")"},
			[]string{"No plugin, so nothing tells an agent"}},
		{"no plugin: how to add one, and the hint for AGENTS.md", initReport{},
			[]string{"  plugin   none; to add one later, name its provider under providers: in .reeve/config.yaml (on a branch, then reeve done), then run reeve init --plugins\n", noPluginHint},
			nil},
		{"no reviewer: on the list", initReport{},
			[]string{"  - set reviewers: in .reeve/config.yaml, or reviewers: [] to go without review; without either, reeve done fails\n"},
			nil},
		{"a provider's reviewers", initReport{chosen: []string{providertest.ID}, providers: []*provider.Provider{fake}},
			nil, []string{"set reviewers:"}},
		{"reviewers: [] turns review off", initReport{noReview: true},
			nil, []string{"set reviewers:"}},
		{"the git hooks, then the note", initReport{hooks: []string{".git/hooks/pre-commit"}, hooksNote: "\nNo reeve git hooks: x."},
			[]string{"\ngit hooks for this clone (reeve remove takes them out):\n  .git/hooks/pre-commit\n",
				"  pre-commit runs reeve check; pre-push lets only reeve done push a session branch or an agent's push; reference-transaction keeps an agent from moving main\n", "\nNo reeve git hooks: x.\n"},
			nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := initSummary(tt.r)
			at := 0
			for _, w := range tt.want {
				i := strings.Index(got[at:], w)
				if i < 0 {
					t.Fatalf("missing %q after byte %d in:\n%s", w, at, got)
				}
				at += i + len(w)
			}
			for _, w := range tt.without {
				if strings.Contains(got, w) {
					t.Errorf("has %q:\n%s", w, got)
				}
			}
		})
	}
}

func TestInitFiles(t *testing.T) {
	t.Parallel()
	files, err := initFiles(initReport{chosen: []string{"fake"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Errorf("files %v, want config.yaml alone", slices.Collect(maps.Keys(files)))
	}
	c, err := config.ParseConfig("config.yaml", []byte(files[config.ConfigPath]))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Providers) != 1 {
		t.Errorf("config %+v", c)
	}
}
