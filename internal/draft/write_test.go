package draft

import (
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
)

// The draft's slots replace the config's; its comments, other keys, other
// slots and format_check stay.
func TestRenderConfig(t *testing.T) {
	t.Parallel()
	in := "# reeve settings\n" + config.VersionLine() + "providers: [claude]\n# The checks\ncommands:\n  test: make test\n  audit: old-audit\n  # after each edit\n  format_check: gofmt -l {file}\ntests: ['**/*_test.go']\n"
	c := config.Commands{
		Setup: config.Lines{{Run: "go mod download"}},
		Test:  config.Lines{{Run: "go test ./..."}, {Dir: "web", Run: "npm test"}},
		Lint:  config.Lines{{Run: "go vet ./..."}},
	}
	out, err := renderConfig([]byte(in), c)
	if err != nil {
		t.Fatal(err)
	}
	got, err := config.ParseConfig("x", out)
	if err != nil {
		t.Fatal(err)
	}
	if l := got.Commands.Of("test"); len(l) != 2 || l[1] != (config.Line{Dir: "web", Run: "npm test"}) {
		t.Errorf("test %v", l)
	}
	if got.Commands.FormatCheck != "gofmt -l {file}" || len(got.Commands.Of("setup")) != 1 || len(got.Tests) != 1 {
		t.Errorf("config %+v", got)
	}
	for _, want := range []string{"# reeve settings", "# The checks\ncommands:", "providers: [claude]", "  # after each edit\n  format_check:"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("lost %q:\n%s", want, out)
		}
	}
	if strings.Contains(string(out), "make test") {
		t.Errorf("kept the replaced test line:\n%s", out)
	}
	if l := got.Commands.Of("audit"); len(l) != 1 || l[0].Run != "old-audit" {
		t.Errorf("lost the audit the draft left out: %v", l)
	}
}

// reeve init's empty commands: keeps its comment; a {} becomes a block, and
// a config without the key gets it.
func TestRenderConfigFillsAnEmptyCommands(t *testing.T) {
	t.Parallel()
	c := config.Commands{Test: config.Lines{{Run: "go test ./..."}}}
	for _, empty := range []string{"# The checks\ncommands:\n", "# The checks\ncommands: {}\n", ""} {
		out, err := renderConfig([]byte(config.VersionLine()+empty), c)
		want := "commands:\n  test:\n    - go test ./...\n"
		if empty != "" {
			want = "# The checks\n" + want
		}
		if err != nil || !strings.Contains(string(out), want) {
			t.Errorf("%q: %v:\n%s", empty, err, out)
		}
	}
}

func TestRenderConfigRefuses(t *testing.T) {
	t.Parallel()
	if _, err := renderConfig([]byte("version: 99\n"), config.Commands{}); err == nil {
		t.Error("rendered a config of another version")
	}
	if _, err := renderConfig([]byte(config.VersionLine()), config.Commands{Test: config.Lines{{Dir: "../x", Run: "make"}}}); err == nil || !strings.Contains(err.Error(), "not a folder inside the repo") {
		t.Errorf("a dir outside the repo: %v", err)
	}
}
