package draft

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func statuses(r Result) string {
	var out []string
	for _, v := range r.Lines {
		out = append(out, v.Status)
	}
	return strings.Join(out, " ")
}

// Boundary: the lines run by sh in a temporary worktree of HEAD, in reeve
// done's order (setup, lint, test, audit), and the config written in the
// working tree once every line passed.
func TestRun(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	root := testenv.Repo(t, map[string]string{"go.mod": "module x\n", config.ConfigPath: config.VersionLine() + "commands:\n"})
	bad := "commands:\n  test: test -f go.mod\n  lint:\n    - test -f go.mod\n    - touch made.txt\n  audit: no-such-audit-tool\n"
	r, err := Run(Options{Dir: root, Input: []byte(bad), Write: true, Timeout: time.Minute})
	if err != nil || r.OK || r.Written != "" || statuses(r) != "ok failed ok failed" {
		t.Fatalf("%+v, %v", r, err)
	}
	if !strings.Contains(r.Lines[1].Why, "changed the tree") || !strings.Contains(r.Lines[3].Why, "couldn't run") {
		t.Errorf("why: %+v", r.Lines)
	}
	good := "commands:\n  test: test -f go.mod\n  lint: test -f go.mod\n"
	r, err = Run(Options{Dir: root, Input: []byte(good), Write: true, Timeout: time.Minute})
	if err != nil || !r.OK || r.Written != config.ConfigPath {
		t.Fatalf("%+v, %v", r, err)
	}
	data, _ := os.ReadFile(filepath.Join(root, config.ConfigPath))
	if c, err := config.ParseConfig("x", data); err != nil || len(c.Commands.Of("lint")) != 1 {
		t.Errorf("config %+v, %v:\n%s", c, err, data)
	}
}

// Boundary: a recognised stack without a test line runs nothing; a folder
// that isn't committed fails its line, even when setup makes it.
func TestRunFloorAndUncommittedFolder(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	root := testenv.Repo(t, map[string]string{"go.mod": "module x\n", config.ConfigPath: config.VersionLine()})
	r, err := Run(Options{Dir: root, Input: []byte("commands:\n  lint: touch ran\n")})
	if err != nil || len(r.Problems) != 1 || !strings.Contains(r.Problems[0], "no test line: reeve recognised go (go.mod)") || len(r.Lines) != 0 {
		t.Fatalf("%+v, %v", r, err)
	}
	testenv.Write(t, filepath.Join(root, "web", "x"), "")
	r, err = Run(Options{Dir: root, Input: []byte("commands:\n  setup: mkdir web\n  test: [{dir: web, run: \"true\"}]\n  lint: \"true\"\n"), Timeout: time.Minute})
	if err != nil || r.OK || !strings.Contains(r.Lines[2].Why, "dir web is not in the last commit") {
		t.Fatalf("%+v, %v", r, err)
	}
}

// Boundary: a lint line that changes a file setup already changed, or adds
// one to a folder setup made, is still seen.
func TestRunSeesLintChangesAfterSetup(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	root := testenv.Repo(t, map[string]string{"Makefile": "x:\n", config.ConfigPath: config.VersionLine()})
	in := `commands:
  setup: echo a >> Makefile && mkdir -p gen && touch gen/a
  lint:
    - echo b >> Makefile
    - touch gen/b
    - cat Makefile
  test: "true"
`
	r, err := Run(Options{Dir: root, Input: []byte(in), Timeout: time.Minute})
	if err != nil || statuses(r) != "ok failed failed ok ok" {
		t.Fatalf("%q: %+v, %v", statuses(r), r, err)
	}
}

// Boundary: the config's slots the draft leaves out count for the floor,
// run with the draft's, and stay in the file written, which keeps its mode.
func TestRunKeepsTheConfigsOtherSlots(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	root := testenv.Repo(t, map[string]string{"go.mod": "module x\n", config.ConfigPath: config.VersionLine() + "commands:\n  lint: test -f go.mod\n  audit: no-such-audit-tool\n"})
	path := filepath.Join(root, config.ConfigPath)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Run(Options{Dir: root, Input: []byte("commands:\n  test: test -f go.mod\n  audit: \"true\"\n"), Write: true, Timeout: time.Minute})
	if err != nil || !r.OK || len(r.Problems) != 0 || statuses(r) != "ok ok ok" {
		t.Fatalf("%+v, %v", r, err)
	}
	data, _ := os.ReadFile(path)
	c, err := config.ParseConfig("x", data)
	if err != nil || len(c.Commands.Of("lint")) != 1 || c.Commands.Of("audit")[0].Run != "true" {
		t.Errorf("config %v:\n%s", err, data)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v", fi.Mode(), err)
	}
}

// Boundary: the config file, edited while a line runs: a slot the draft
// leaves out that changed isn't written unrun.
func TestRunRefusesAConfigChangedWhileRunning(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	root := testenv.Repo(t, map[string]string{config.ConfigPath: config.VersionLine() + "commands:\n  lint: \"true\"\n"})
	path := filepath.Join(root, config.ConfigPath)
	edit := func(_, _ string, _ time.Duration, _ io.Writer) (int, bool, error) {
		return 0, false, os.WriteFile(path, []byte(config.VersionLine()+"commands:\n  lint: never-ran\n"), 0o644)
	}
	r, err := Run(Options{Dir: root, Input: []byte("commands:\n  test: \"true\"\n"), Write: true, Shell: edit})
	if err != nil || r.OK || r.Written != "" || len(r.Problems) != 1 || !strings.Contains(r.Problems[0], "changed while the lines ran") {
		t.Fatalf("%+v, %v", r, err)
	}
}

// Boundary: the working tree's config file, which must be there.
func TestRunNeedsAConfig(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	root := testenv.Repo(t, map[string]string{"x": ""})
	if _, err := Run(Options{Dir: root, Input: []byte("commands:\n  test: \"true\"\n")}); err == nil || !strings.Contains(err.Error(), "run reeve init first") {
		t.Fatalf("%v", err)
	}
}

// Boundary: a signal while a line runs fails it and stops the run, so the
// lines after it don't run and nothing is written.
func TestRunStopsOnASignal(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	root := testenv.Repo(t, map[string]string{config.ConfigPath: config.VersionLine()})
	var ran []string
	interrupt := func(_, line string, _ time.Duration, _ io.Writer) (int, bool, error) {
		ran = append(ran, line)
		return 130, line == "slow-tests", nil
	}
	in := "commands:\n  test: slow-tests\n  audit: never-runs\n"
	r, err := Run(Options{Dir: root, Input: []byte(in), Write: true, Shell: interrupt})
	if err != nil || r.OK || r.Written != "" || statuses(r) != "failed" || r.Lines[0].Why != "interrupted" || len(ran) != 1 {
		t.Fatalf("ran %q: %+v, %v", ran, r, err)
	}
}
