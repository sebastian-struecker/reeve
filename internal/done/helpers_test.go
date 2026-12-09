package done

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// The claude stub fails a test that forgets to set reviewers.
func TestMain(m *testing.M) {
	testenv.Main(m, testenv.ClaudeStub())
}

func mustWork(t *testing.T, dir string) *state.WorkDir {
	t.Helper()
	w, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// session makes a repo whose main holds config as .reeve/config.yaml, and a
// session branch feature/x (reeve-type chore) checked out with one commit adding work.txt.
func session(t *testing.T, config string) string {
	t.Helper()
	dir := testenv.Repo(t, map[string]string{".reeve/config.yaml": config})
	testenv.Git(t, dir, "checkout", "-q", "-b", "feature/x")
	testenv.Git(t, dir, "config", "branch.feature/x.reeve-type", "chore")
	testenv.Write(t, filepath.Join(dir, "work.txt"), "work\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "work")
	return dir
}

func runDone(t *testing.T, dir string) (int, string, string) {
	t.Helper()
	return runDoneWith(t, dir, deps{})
}

func runDoneWith(t *testing.T, dir string, d deps) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(Options{Dir: dir, Stdout: &out, Stderr: &errb, deps: d})
	return code, out.String(), errb.String()
}
