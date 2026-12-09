package slots

import (
	"bytes"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func settings(t *testing.T, yaml string) *config.Loaded {
	t.Helper()
	s, err := config.Merge("c", []byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	return &config.Loaded{Settings: s}
}

func TestSteps(t *testing.T) {
	t.Parallel()
	l := settings(t, config.VersionLine()+`commands:
  test: [go test ./..., {dir: web, run: npm run test}, "  "]
  lint: go vet ./...
`)
	var got []string
	for _, s := range Steps(l.Settings, "test") {
		got = append(got, s.Name())
	}
	if want := []string{"test (go test ./...)", "test (web: npm run test)"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("test steps %q", got)
	}
	if got := Steps(l.Settings, "audit"); got != nil {
		t.Fatalf("audit steps %+v", got)
	}
}

func TestStepsSummary(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		failed      []string
		notBlocking []string
		single      bool
		want        []string
	}{
		{"all passed: nothing", nil, nil, false, nil},
		{"failures are listed", []string{"test (a) (exit 1)", "test (b) (exit 2)"}, nil, false,
			[]string{"reeve audit: failed: test (a) (exit 1), test (b) (exit 2)"}},
		{"a lone step's failure isn't repeated", []string{"audit (a) (exit 1)"}, nil, true, nil},
		{"not blocking failures say why", nil, []string{"audit (a) (exit 3)"}, true,
			[]string{"reeve audit: failed, not blocking (" + NotBlockingWhy + "): audit (a) (exit 3)"}},
		{"not blocking comes before blocking", []string{"audit (b) (exit 1)"}, []string{"audit (a) (exit 3)"}, false,
			[]string{"reeve audit: failed, not blocking (" + NotBlockingWhy + "): audit (a) (exit 3)", "reeve audit: failed: audit (b) (exit 1)"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := stepsSummary("audit", c.failed, c.notBlocking, c.single); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func runSteps(t *testing.T, root string, l *config.Loaded, args ...string) (int, string, string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	code, err := (&Env{Root: root, Settings: l}).RunSteps("test", args, Streams{Stdout: &out, Stderr: &errb})
	return code, out.String(), errb.String(), err
}

func TestRunSteps(t *testing.T) {
	testenv.Integration(t) // each line runs in sh, in its folder
	t.Parallel()
	root := testenv.Repo(t, nil)
	testenv.Write(t, filepath.Join(root, "web", "package.json"), "{}")
	l := settings(t, config.VersionLine()+`commands:
  test:
    - echo first
    - dir: web
      run: echo "in $(basename "$PWD")" && exit 4
    - echo third
`)
	// Every line runs, in order, past a failure; any failure gives 1.
	code, out, errOut, err := runSteps(t, root, l)
	want := "reeve test: test (echo first)\nfirst\nreeve test: test (web: echo \"in $(basename \"$PWD\")\" && exit 4)\nin web\nreeve test: test (echo third)\nthird\n"
	if err != nil || code != 1 || out != want {
		t.Fatalf("code %d, err %v, stdout:\n%s", code, err, out)
	}
	if !strings.HasPrefix(errOut, "reeve test: failed: test (web: echo") {
		t.Errorf("stderr %q", errOut)
	}
	if _, _, _, err := runSteps(t, root, l, "-run", "x"); err == nil || !strings.Contains(err.Error(), "extra arguments need exactly one") {
		t.Fatalf("args with three lines: %v", err)
	}

	// A lone line takes the arguments, and its exit code passes through.
	one := settings(t, config.VersionLine()+"commands:\n  test: 'sh -c ''echo \"ran$*\"; exit 3'' sh'\n")
	if code, out, _, err := runSteps(t, root, one, "-t", "x y"); err != nil || code != 3 || out != "ran-t x y\n" {
		t.Fatalf("one line: code %d, out %q, err %v", code, out, err)
	}
	if _, _, _, err := runSteps(t, root, settings(t, config.VersionLine())); !errors.As(err, &ErrNotSet{}) {
		t.Fatalf("no lines: %v", err)
	}

	// A branch config that doesn't load says so, and main's line still runs.
	var errb bytes.Buffer
	env := &Env{Root: root, Settings: one, BranchErr: errors.New("bad yaml")}
	if code, err := env.RunSteps("test", nil, Streams{Stdout: &bytes.Buffer{}, Stderr: &errb}); err != nil || code != 3 || !strings.Contains(errb.String(), "doesn't load, so the lines it adds don't run: bad yaml") {
		t.Fatalf("broken branch config: code %d, err %v, stderr %q", code, err, errb.String())
	}
}

// Extra arguments go to main's lines; the branch's sit out, unless main has none.
func TestForArgs(t *testing.T) {
	t.Parallel()
	m, a := Step{Line: config.Line{Run: "m"}}, Step{Line: config.Line{Run: "a"}, Added: true}
	cases := []struct {
		name  string
		steps []Step
		args  []string
		want  []Step
		held  int
	}{
		{"no arguments", []Step{m, a}, nil, []Step{m, a}, 0},
		{"arguments", []Step{m, a}, []string{"-run", "X"}, []Step{m}, 1},
		{"none on main", []Step{a}, []string{"-run", "X"}, []Step{a}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, held := ForArgs(c.steps, c.args)
			if !reflect.DeepEqual(got, c.want) || held != c.held {
				t.Errorf("got %v, %d held", got, held)
			}
		})
	}
}

// A block scalar's lines become one line in the step's name.
func TestStepName(t *testing.T) {
	t.Parallel()
	if got := (Step{Slot: "test", Line: config.Line{Run: "go test ./...\n  go vet ./...\n"}}).Name(); got != "test (go test ./... go vet ./...)" {
		t.Errorf("got %q", got)
	}
}

func TestWithoutGone(t *testing.T) {
	t.Parallel()
	gone := func(dir string) bool { return dir == "web" }
	steps := []Step{
		{Slot: "test", Line: config.Line{Run: "go test ./..."}},
		{Slot: "test", Line: config.Line{Dir: "web", Run: "npm test"}},
		{Slot: "test", Line: config.Line{Dir: "web", Run: "npm run e2e"}, Added: true},
	}
	out, skipped := withoutGone(steps, gone)
	if len(out) != 2 || out[1].Line.Run != "npm run e2e" {
		t.Fatalf("kept %+v", out)
	}
	if len(skipped) != 1 || skipped[0].Line.Run != "npm test" {
		t.Fatalf("skipped %+v", skipped)
	}
}

func TestRunnable(t *testing.T) {
	t.Parallel()
	gone := func(dir string) bool { return dir == "web" }
	mainWeb := Step{Slot: "test", Line: config.Line{Dir: "web", Run: "npm test"}}
	mainRoot := Step{Slot: "test", Line: config.Line{Run: "go test ./..."}}
	added := Step{Slot: "test", Line: config.Line{Run: "make test"}, Added: true}
	cases := []struct {
		name          string
		steps         []Step
		args          []string
		run           []string
		skipped, held int
	}{
		{"main's line gone: args go to the branch's", []Step{mainWeb, added}, []string{"-v"}, []string{"make test"}, 1, 0},
		{"main's line left: args go to it", []Step{mainWeb, mainRoot, added}, []string{"-v"}, []string{"go test ./..."}, 1, 1},
		{"no args: all that can run runs", []Step{mainWeb, mainRoot, added}, nil, []string{"go test ./...", "make test"}, 1, 0},
		{"every line gone: none runs", []Step{mainWeb}, nil, nil, 1, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			run, skipped, held := runnable(c.steps, c.args, gone)
			var got []string
			for _, s := range run {
				got = append(got, s.Line.Run)
			}
			if !reflect.DeepEqual(got, c.run) || len(skipped) != c.skipped || held != c.held {
				t.Fatalf("run %q, skipped %d, held %d", got, len(skipped), held)
			}
		})
	}
}
