package flow

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/stacks"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: the stacks recognised in a real tree, and their suggestions: a
// folder's line in that folder, and a Makefile whose targets Go already
// runs offers nothing.
func TestSuggestions(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	root := testenv.Repo(t, map[string]string{
		"go.mod":           "module x\n",
		"Makefile":         "test:\n\tgo test ./...\n",
		"web/package.json": `{"scripts": {"test": "vitest run"}}`,
	})
	var got []string
	for _, s := range suggestions(stacks.Recognise(root)) {
		got = append(got, s.key+": "+s.lines["test"].String())
	}
	if want := "go: make test|node@web: web: npm run test"; strings.Join(got, "|") != want {
		t.Errorf("got %q", got)
	}
}

func TestAskStacks(t *testing.T) {
	t.Parallel()
	sugs := []suggestion{
		{key: "go", file: "go.mod", lines: map[string]config.Line{"test": {Run: "go test ./..."}}},
		{key: "node@web", file: "web/package.json", lines: map[string]config.Line{"test": {Dir: "web", Run: "npm test"}}},
	}
	tests := []struct {
		name, answers string
		taken, left   string
	}{
		{"Enter and y take", "\ny\n", "go,node@web", ""},
		{"n leaves one", "n\n\n", "node@web", "go"},
		{"input that runs out takes no more", "\n", "go", "node@web"},
		{"no input takes nothing", "", "", "go,node@web"},
	}
	keys := func(ss []suggestion) string {
		var out []string
		for _, s := range ss {
			out = append(out, s.key)
		}
		return strings.Join(out, ",")
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			taken, left := askStacks(bufio.NewReader(strings.NewReader(tt.answers)), &out, sugs)
			if keys(taken) != tt.taken || keys(left) != tt.left {
				t.Errorf("taken %q, left %q; asked:\n%s", keys(taken), keys(left), out.String())
			}
			if !strings.Contains(out.String(), "  go (go.mod): test: go test ./...\nAdd these to commands:? [Y/n] ") {
				t.Errorf("asked:\n%s", out.String())
			}
		})
	}
}

// Boundary: the config.yaml reeve init writes in a real repo after the
// questions on a terminal.
func TestInitTakesCommandsOnATerminal(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{"go.mod": "module x\n"})
	// Go without review: y; the go stack: Enter.
	out, _, err := initIn(repo, ProviderNone, InitOptions{TTY: true, Stdin: strings.NewReader("y\n\n")})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repo, config.ConfigPath))
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.ParseConfig("config.yaml", data)
	if err != nil || len(c.Commands.Of("test")) != 1 || len(c.Reviewers) != 0 || !reflect.DeepEqual(c.Tests, []string{"**/*_test.go"}) {
		t.Fatalf("config %+v, %v:\n%s", c, err, data)
	}
	if !strings.Contains(out, "  commands go (go.mod): test: ") || strings.Contains(out, "reeve suggests these commands") {
		t.Errorf("stdout:\n%s", out)
	}
}

func TestTestGlobs(t *testing.T) {
	t.Parallel()
	goStack := &stacks.Stack{Tests: []string{"**/*_test.go"}}
	node := &stacks.Stack{Tests: []string{"**/*.test.ts", "**/__tests__/**"}}
	recs := []stacks.Recognition{{Key: "go", Stack: goStack}, {Key: "node@web", Stack: node}, {Key: "go@api", Stack: goStack}}
	want := []string{"**/*_test.go", "**/*.test.ts", "**/__tests__/**"}
	if got := testGlobs(recs); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := testGlobs(nil); got != nil {
		t.Errorf("none: %q", got)
	}
}
