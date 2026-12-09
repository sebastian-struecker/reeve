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
			"reeve is already set up in this repo (main has .reeve/config.yaml); to refresh reeve's .gitignore block for a newer reeve, use `reeve init --upgrade` on a branch (" + reevesync.UpgradeHint + ")"},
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
	goSug := suggestion{key: "go", file: "go.mod", lines: map[string]config.Line{"test": {Run: "go test ./..."}}}
	tests := []struct {
		name    string
		r       initReport
		want    []string // in this order
		without []string
	}{
		{"set up, then the suggestions, then the commit",
			initReport{level: config.Standard, left: []suggestion{goSug}, tests: []string{"**/*_test.go"}},
			[]string{"reeve is set up in this repo (level standard).", "  tests    **/*_test.go\n", "reeve suggests these commands", "  go (go.mod): test: go test ./...",
				"\nBefore your first reeve done:\n  - set commands: test and lint in .reeve/config.yaml (reeve's suggestions are above); without them reeve done skips those checks\n",
				"\nCommit this on main yourself (reeve never commits):"},
			nil},
		{"nothing suggested", initReport{level: config.Standard},
			[]string{"  tests    no test files recognised; list their globs under tests: in .reeve/config.yaml\n",
				"  - set commands: test and lint in .reeve/config.yaml; without them reeve done skips those checks\n"},
			[]string{"reeve suggests these commands", "suggestions are above"}},
		{"a taken suggestion fills its slots", initReport{level: config.Standard, chosen: []string{providertest.ID}, providers: []*provider.Provider{fake},
			taken: []suggestion{{key: "go", file: "go.mod", lines: map[string]config.Line{"test": {Run: "go test ./..."}}}}},
			[]string{"  - set commands: lint in .reeve/config.yaml; without them"},
			nil},
		{"a complete setup has no list", initReport{level: config.Standard, chosen: []string{providertest.ID}, providers: []*provider.Provider{fake},
			taken: []suggestion{{key: "go", file: "go.mod", lines: map[string]config.Line{"test": {Run: "go test ./..."}, "lint": {Run: "go vet ./..."}}}}},
			nil, []string{"Before your first reeve done"}},
		{"the commit adds .gitignore only with reeve's block", initReport{level: config.Standard, hasBlock: true, chosen: []string{providertest.ID}, providers: []*provider.Provider{fake}},
			[]string{"  .gitignore  reeve's block ignores " + providertest.SettingsFile, "  git add .reeve .gitignore && git commit -m"},
			nil},
		{"without a block the commit adds .reeve alone", initReport{level: config.Standard},
			[]string{"  git add .reeve && git commit -m"},
			[]string{".gitignore"}},
		{"a plugin names its local files and drops the hint", initReport{level: config.Standard, providers: []*provider.Provider{fake}},
			[]string{"  plugin   enabled for this repo only (fake: " + providertest.SettingsFile + ")"},
			[]string{"No plugin, so nothing tells an agent"}},
		{"no plugin: how to add one, and the hint for AGENTS.md", initReport{level: config.Standard},
			[]string{"  plugin   none; to add one later, name its provider under providers: in .reeve/config.yaml (on a branch, then reeve done), then run reeve init --plugins\n", noPluginHint},
			nil},
		{"no reviewer: on the list", initReport{level: config.Standard},
			[]string{"  - set reviewers: in .reeve/config.yaml, or reviewers: [] to go without review; without either, reeve done fails\n"},
			nil},
		{"a provider's reviewers", initReport{level: config.Standard, chosen: []string{providertest.ID}, providers: []*provider.Provider{fake}},
			nil, []string{"set reviewers:"}},
		{"reviewers: [] turns review off", initReport{level: config.Standard, noReview: true},
			nil, []string{"set reviewers:"}},
		{"the git hooks, then the note", initReport{level: config.Standard, hooks: []string{".git/hooks/pre-commit"}, hooksNote: "\nNo reeve git hooks: x."},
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

func TestFoundText(t *testing.T) {
	t.Parallel()
	goSug := suggestion{key: "go", file: "go.mod", lines: map[string]config.Line{"test": {Run: "go test ./..."}, "lint": {Run: "go vet ./..."}}}
	webSug := suggestion{key: "node@web", file: "web/package.json", lines: map[string]config.Line{"test": {Dir: "web", Run: "npm test"}}}
	tests := []struct {
		name        string
		taken, left []suggestion
		want        string
	}{
		{"nothing found", nil, nil, ""},
		{"none taken", nil, []suggestion{goSug, webSug},
			"reeve suggests these commands; add the ones you want to commands: in .reeve/config.yaml:\n" +
				"  go (go.mod): test: go test ./...; lint: go vet ./...\n  node@web (web/package.json): test: npm test\n"},
		{"all taken", []suggestion{goSug}, nil, "  commands go (go.mod): test: go test ./...; lint: go vet ./...\n"},
		{"some taken", []suggestion{goSug}, []suggestion{webSug},
			"  commands go (go.mod): test: go test ./...; lint: go vet ./...\n" +
				"reeve suggests these commands; add the ones you want to commands: in .reeve/config.yaml:\n  node@web (web/package.json): test: npm test\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := foundText(tt.taken, tt.left); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestInitFiles(t *testing.T) {
	t.Parallel()
	files, err := initFiles(initReport{level: config.Strict, chosen: []string{"fake"}})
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
	if c.Level != config.Strict || len(c.Providers) != 1 {
		t.Errorf("config %+v", c)
	}
}
