package flow

import (
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
)

func mustRender(t *testing.T, r initReport) string {
	t.Helper()
	out, err := renderConfig(r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A first init's files, byte for byte: the comments are the user's guide.
func TestRenderConfigGolden(t *testing.T) {
	t.Parallel()
	want := `# reeve settings for this repo. reeve reads them from main; anything not set
# here comes from reeve's defaults.
` + config.VersionLine() + `providers: [claude]
# The repo's checks: reeve done runs each line of test, lint and audit
# (a {dir, run} line in that folder, any other from the repo root), and
# format_check after each edit ({file} is the edited file). reeve start
# runs setup in each new worktree, such as installing dependencies.
`
	if got := mustRender(t, initReport{chosen: []string{"claude"}}); got != want {
		t.Errorf("config:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderConfigParses(t *testing.T) {
	t.Parallel()
	out := mustRender(t, initReport{chosen: []string{}})
	c, err := config.ParseConfig("config.yaml", []byte(out))
	if err != nil {
		t.Fatalf("%q: err=%v", out, err)
	}
	if c.Version != config.Version || len(c.Providers) != 0 {
		t.Fatalf("%q: got %+v", out, c)
	}
}

// The commands taken on init's terminal, in the order taken, below the comment.
func TestRenderConfigTakenCommands(t *testing.T) {
	t.Parallel()
	out := mustRender(t, initReport{taken: []suggestion{
		{key: "go", lines: map[string]config.Line{"test": {Run: "go test ./..."}, "lint": {Run: "true"}}},
		{key: "node@web", lines: map[string]config.Line{"test": {Dir: "web", Run: "npm run test"}, "setup": {Run: "pnpm install --frozen-lockfile"}}},
		{key: "node@ui", lines: map[string]config.Line{"setup": {Run: "pnpm install --frozen-lockfile"}}},
	}})
	want := commandsComment + "commands:\n  test:\n    - go test ./...\n    - dir: web\n      run: npm run test\n  lint:\n    - \"true\"\n  setup:\n    - pnpm install --frozen-lockfile\n"
	if !strings.HasSuffix(out, want) {
		t.Fatalf("got:\n%s", out)
	}
	c, err := config.ParseConfig("config.yaml", []byte(out))
	if err != nil || len(c.Commands.Of("test")) != 2 || c.Commands.Of("lint")[0].Run != "true" {
		t.Fatalf("%+v %v", c, err)
	}
}

// The recognised stacks' test globs go under tests:, after the commands.
func TestRenderConfigTests(t *testing.T) {
	t.Parallel()
	out := mustRender(t, initReport{tests: []string{"**/*_test.go", "**/__tests__/**"}})
	if want := testsComment + "tests:\n  - '**/*_test.go'\n  - '**/__tests__/**'\n"; !strings.HasSuffix(out, want) {
		t.Fatalf("got:\n%s", out)
	}
	c, err := config.ParseConfig("config.yaml", []byte(out))
	if err != nil || len(c.Tests) != 2 || !c.IsTestFile("x/a_test.go") {
		t.Fatalf("%+v %v", c, err)
	}
	if out := mustRender(t, initReport{}); strings.Contains(out, "tests:") {
		t.Fatalf("no globs, still a tests: key:\n%s", out)
	}
}

// Without any taken, reeve init writes no commands: at all.
func TestRenderConfigNoCommands(t *testing.T) {
	t.Parallel()
	if out := mustRender(t, initReport{}); strings.Contains(out, "\ncommands:") {
		t.Fatalf("empty:\n%s", out)
	}
}

// Told to go without review, init writes reviewers: [], which reeve done takes as a choice.
func TestRenderConfigNoReview(t *testing.T) {
	t.Parallel()
	out := mustRender(t, initReport{noReview: true})
	s, err := config.Merge("config.yaml", []byte(out))
	if err != nil || !s.ReviewersSet || len(s.Reviewers) != 0 {
		t.Fatalf("%q: %+v %v", out, s, err)
	}
}
