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
# runs setup in each new worktree, such as installing dependencies. An
# agent can draft them with reeve commands; reeve runs each before it
# writes them here.
commands:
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

// The recognised stacks' test globs go under tests:, after commands:.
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

// reeve init writes an empty commands:, below its comment, for an agent
// or the human to fill in place.
func TestRenderConfigNoCommands(t *testing.T) {
	t.Parallel()
	out := mustRender(t, initReport{})
	c, err := config.ParseConfig("config.yaml", []byte(out))
	if err != nil || !strings.Contains(out, "\ncommands:\n") || len(c.Commands.Of("test")) != 0 {
		t.Fatalf("%v:\n%s", err, out)
	}
	filled := strings.Replace(out, "\ncommands:\n", "\ncommands:\n  test: go test ./...\n", 1)
	if c, err := config.ParseConfig("config.yaml", []byte(filled)); err != nil || len(c.Commands.Of("test")) != 1 {
		t.Fatalf("filled in by hand: %+v, %v:\n%s", c, err, filled)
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
