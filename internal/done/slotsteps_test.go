package done

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Every line of a slot runs, one after another, past a failure, each in its
// folder.
func TestSlotSteps(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+`reviewers: []
commands:
  test:
    - echo go >> order
    - dir: web
      run: echo "web in $(basename "$PWD")" >> ../order && exit 2
    - echo last >> order
`)
	testenv.Write(t, filepath.Join(r.root, "web", "package.json"), "{}")
	var got []string
	for _, s := range parallel(r.slotSteps("test", false, "")...) {
		got = append(got, string(s.Status)+" "+s.Name+" "+s.Note)
	}
	want := []string{"ok test (echo go >> order) ", `failed test (web: echo "web in $(basename "$PWD")" >> ../order && exit 2) exit 2`, "ok test (echo last >> order) "}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("steps %q", got)
	}
	order, _ := os.ReadFile(filepath.Join(r.root, "order"))
	if string(order) != "go\nweb in web\nlast\n" {
		t.Fatalf("order %q", order)
	}
	for _, s := range parallel(r.slotSteps("test", true, "--skip-tests")...) {
		if s.Status != Skipped || s.Note != "skipped by --skip-tests" {
			t.Errorf("skipped: %+v", s)
		}
	}
}

func TestSlotStepsNone(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"reviewers: []\n")
	steps := parallel(r.slotSteps("lint", false, "")...)
	if len(steps) != 1 || steps[0].Name != "lint" || steps[0].Status != Skipped || steps[0].Note != "commands.lint not set" {
		t.Errorf("%+v", steps)
	}
}

// A line the branch's config adds runs after main's, marked, and its failure
// keeps the mark.
func TestSlotStepsBranchLines(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"reviewers: []\ncommands: {test: echo main}\n")
	testenv.Write(t, filepath.Join(r.root, config.ConfigPath), config.VersionLine()+"commands: {test: [echo main, exit 3], lint: echo lint}\n")
	var got []string
	for _, slot := range []string{"test", "lint"} {
		for _, s := range parallel(r.slotSteps(slot, false, "")...) {
			got = append(got, string(s.Status)+" "+s.Name+" "+s.Note)
		}
	}
	want := []string{"ok test (echo main) ", "failed test (exit 3) added on this branch; exit 3", "ok lint (echo lint) added on this branch"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("steps %q", got)
	}
}

// reeve check warns when the branch's config doesn't load, and still runs main's lint.
func TestCheckStepsBrokenBranchConfig(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"reviewers: []\ncommands: {lint: \"true\"}\n")
	testenv.Write(t, filepath.Join(r.root, config.ConfigPath), "commands: [\n")
	var got []string
	for _, s := range r.checkSteps(nil) {
		got = append(got, string(s.Status)+" "+s.Name)
	}
	if want := []string{"ok lint (true)", "warning branch config"}; len(got) < 2 || !reflect.DeepEqual(got[:2], want) {
		t.Errorf("steps %q", got)
	}
}

// In the cheap stage the audits run after the lint steps, one after
// another; --skip-checks skips them too. No audit step adds nothing.
func TestLintAndAuditSteps(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+`reviewers: []
commands:
  lint: echo lint >> order
  audit: 'echo audit >> order; exit 1'
`)
	r.files = []gitx.FileStatus{{Status: 'M', Path: "go.sum"}}
	var got []string
	for _, s := range parallel(r.lintAndAuditSteps(false, "")...) {
		got = append(got, string(s.Status)+" "+s.Name)
	}
	if want := []string{"ok lint (echo lint >> order)", "failed audit (echo audit >> order; exit 1)"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("steps %q", got)
	}
	if order, _ := os.ReadFile(filepath.Join(r.root, "order")); string(order) != "lint\naudit\n" {
		t.Fatalf("order %q", order)
	}
	// Only a .go file changed: the audit's failure doesn't block.
	r.files = []gitx.FileStatus{{Status: 'M', Path: "main.go"}}
	if s := parallel(r.lintAndAuditSteps(false, "")...); s[1].Status != NotBlocking {
		t.Fatalf("untouched audit: %+v", s[1])
	}
	for _, s := range parallel(r.lintAndAuditSteps(true, "--skip-checks")...) {
		if s.Status != Skipped || s.Note != "skipped by --skip-checks" {
			t.Errorf("skipped: %+v", s)
		}
	}
	r, _ = fakeRun(t, config.VersionLine()+"reviewers: []\n")
	if s := parallel(r.lintAndAuditSteps(false, "")...); len(s) != 1 || s[0].Name != "lint" {
		t.Fatalf("no audit step: %+v", s)
	}
}

// A line of main's whose folder the branch removed is skipped, not failed:
// the branch's change to commands: waits for the merge. A folder main
// doesn't have either is a mistake in dir:, and fails.
func TestSlotStepsGoneFolder(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"reviewers: []\ncommands:\n  test: [{dir: web, run: npm test}, {dir: api, run: \"true\"}, {dir: wbe, run: \"true\"}]\n")
	r.d.mainFiles = func(string) ([]string, error) { return []string{"web/package.json", "api/go.mod"}, nil }
	testenv.Write(t, filepath.Join(r.root, "api", "go.mod"), "module x\n")
	var got []string
	for _, s := range parallel(r.slotSteps("test", false, "")...) {
		got = append(got, string(s.Status)+" "+s.Note)
	}
	if len(got) != 3 || !strings.HasPrefix(got[2], "failed ") {
		t.Fatalf("steps %q", got)
	}
	if want := []string{"skipped web/ is gone on this branch", "ok "}; !reflect.DeepEqual(got[:2], want) {
		t.Fatalf("steps %q", got)
	}
}

// A line the branch adds in a folder main has and the branch deleted is the
// branch's mistake: it runs and fails rather than being skipped as gone.
func TestSlotStepsAddedLineGoneFolder(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"reviewers: []\ncommands: {lint: \"true\"}\n")
	r.d.mainFiles = func(string) ([]string, error) { return []string{"web/package.json"}, nil }
	testenv.Write(t, filepath.Join(r.root, config.ConfigPath), config.VersionLine()+"commands: {lint: [\"true\", {dir: web, run: \"true\"}]}\n")
	steps := parallel(r.slotSteps("lint", false, "")...)
	if len(steps) != 2 || steps[1].Status != Failed || !strings.HasPrefix(steps[1].Note, addedNote+"; ") {
		t.Fatalf("steps %+v", steps)
	}
}

func TestBranchConfigStep(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, config string
		status       Status
	}{
		{"none", "", ""},
		{"loads", config.VersionLine() + "commands:\n  test: x\n", ""},
		{"doesn't load", config.VersionLine() + "nope: 1\n", Failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, _ := fakeRun(t, config.VersionLine()+"reviewers: []\n")
			if tc.config != "" {
				testenv.Write(t, filepath.Join(r.root, config.ConfigPath), tc.config)
			}
			var s Step
			r.branchConfigStep(&s)
			if s.Status != tc.status {
				t.Errorf("%+v", s)
			}
		})
	}
}
