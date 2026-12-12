package flow

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/stacks"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: the config.yaml reeve init writes in a real repo after the
// questions on a terminal: the stacks' test globs, and no commands, which
// it no longer asks about.
func TestInitOnATerminalWritesNoCommands(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{"go.mod": "module x\n", "web/package.json": "{}\n"})
	// Go without review: y; nothing more is asked.
	out, _, err := initIn(repo, ProviderNone, InitOptions{TTY: true, Stdin: strings.NewReader("y\n")})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repo, config.ConfigPath))
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.ParseConfig("config.yaml", data)
	want := []string{"**/*_test.go", "**/*.{test,spec}.{js,jsx,ts,tsx,mjs,cjs,mts,cts}", "**/__tests__/**"}
	if err != nil || len(c.Commands.Of("test")) != 0 || len(c.Reviewers) != 0 || !reflect.DeepEqual(c.Tests, want) {
		t.Fatalf("config %+v, %v:\n%s", c, err, data)
	}
	if !strings.Contains(out, "  stacks   go (go.mod), node@web (web/package.json)\n") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestStacksText(t *testing.T) {
	t.Parallel()
	s := &stacks.Stack{}
	if got := stacksText([]stacks.Recognition{{Key: "go", Stack: s, File: "go.mod"}, {Key: "node@web", Stack: s, File: "web/package.json"}}); got != "go (go.mod), node@web (web/package.json)" {
		t.Errorf("%q", got)
	}
	if got := stacksText(nil); got != "" {
		t.Errorf("none: %q", got)
	}
}
