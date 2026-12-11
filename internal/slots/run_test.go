package slots

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestOpenFindsTheRoot(t *testing.T) {
	testenv.Integration(t) // Open finds the worktree's root from a subfolder
	t.Parallel()
	root := testenv.Repo(t, map[string]string{".reeve/config.yaml": config.VersionLine() + "providers: [claude]\n"})
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	env, err := Open(sub)
	if err != nil || env.Root != root {
		t.Fatalf("Open = %+v, %v; want root %s", env, err, root)
	}
}

// A branch that deletes the folder of one of main's lines and adds a line of
// its own: as in reeve done, main's line is skipped and the added one runs.
func TestPlanAddedLineBesideGoneFolder(t *testing.T) {
	testenv.Integration(t) // which folders the branch deleted comes from git's main and the worktree
	t.Parallel()
	root := testenv.Repo(t, map[string]string{
		".reeve/config.yaml": config.VersionLine() + "commands:\n  test: [{dir: web, run: npm test}]\n",
		"web/package.json":   "{}\n",
	})
	testenv.Git(t, root, "switch", "-q", "-c", "feat/x")
	testenv.Git(t, root, "rm", "-q", "-r", "web")
	testenv.Write(t, filepath.Join(root, ".reeve", "config.yaml"), config.VersionLine()+"commands:\n  test: [\"true\"]\n")
	env, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range env.Plan("test") {
		got = append(got, s.Name())
	}
	if want := []string{"test (web: npm test)", "test (true)"}; !slices.Equal(got, want) {
		t.Fatalf("plan %q, want %q", got, want)
	}
	var out, errb bytes.Buffer
	code, err := env.RunSteps("test", nil, Streams{Stdout: &out, Stderr: &errb})
	if code != 0 || err != nil || !strings.Contains(errb.String(), "skipped test (web: npm test): web/ is gone on this branch") {
		t.Fatalf("RunSteps = %d, %v; stderr %q", code, err, errb.String())
	}
}

// A line that can't start (its folder is missing) fails like any other and
// the rest still run, as reeve start's setup does.
func TestRunStepsGoesOnPastALineThatCantStart(t *testing.T) {
	testenv.Integration(t) // starting a command in a folder that isn't there
	t.Parallel()
	root := testenv.Repo(t, map[string]string{
		".reeve/config.yaml": config.VersionLine() + "commands:\n  setup: [{dir: gen, run: \"true\"}, touch ok]\n",
	})
	env, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code, err := env.RunSteps("setup", nil, Streams{Stdout: &out, Stderr: &errb})
	if code != 1 || err != nil || !strings.Contains(errb.String(), "reeve setup: failed: setup (gen: true) (") {
		t.Fatalf("RunSteps = %d, %v; stderr %q", code, err, errb.String())
	}
	if _, err := os.Stat(filepath.Join(root, "ok")); err != nil {
		t.Error("the line after it didn't run")
	}
}

// An audit line that can't start doesn't block when the audit doesn't.
func TestRunStepsALineThatCantStartIsNotBlockingInAnAudit(t *testing.T) {
	testenv.Integration(t) // starting a command in a folder that isn't there
	t.Parallel()
	root := testenv.Repo(t, map[string]string{
		".reeve/config.yaml": config.VersionLine() + "commands:\n  audit: [{dir: gen, run: \"true\"}, \"true\"]\n",
	})
	env, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code, err := env.RunSteps("audit", nil, Streams{Stdout: &out, Stderr: &errb})
	if code != 0 || err != nil || !strings.Contains(errb.String(), "failed, not blocking") {
		t.Fatalf("RunSteps = %d, %v; stderr %q", code, err, errb.String())
	}
}
