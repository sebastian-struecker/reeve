package done

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/slots"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: the passed steps file under .git/reeve; the human's rerun on the
// same tree runs no test again and approves the change to what main's checks run.
func TestTheHumansRerunReusesPassedSteps(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\nlevel: standard\nreviewers: []\ncommands:\n  test: sh t.sh\n")
	testenv.Git(t, dir, "checkout", "-q", "main")
	testenv.Write(t, filepath.Join(dir, "t.sh"), "exit 0\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "t.sh")
	testenv.Git(t, dir, "checkout", "-q", "feature/x")
	testenv.Git(t, dir, "rebase", "-q", "main")
	testenv.Write(t, filepath.Join(dir, "t.sh"), "true\n")
	testenv.Git(t, dir, "commit", "-q", "-am", "edit t.sh")

	code, out, errs := runDone(t, dir)
	passed := mustWork(t, dir).Passed("feature/x")
	if code != ExitNeedsYou || !strings.Contains(out, "Needs you: the change to t.sh") {
		t.Fatalf("agent: exit %d\n%s\n%s", code, out, errs)
	}
	if _, err := os.Stat(passed); err != nil {
		t.Fatalf("no passed steps: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code = Run(Options{Dir: dir, TTY: true, Stdin: strings.NewReader("y\n"), Stdout: &stdout, Stderr: &stderr})
	if code != ExitOK || !strings.Contains(stdout.String(), passedBefore) {
		t.Fatalf("human: exit %d\n%s\n%s", code, stdout.String(), stderr.String())
	}

	// reeve report: the current branch's, a named one's, none for another.
	var current, named bytes.Buffer
	if err := PrintReport(dir, "", &current); err != nil || !strings.Contains(current.String(), "feature/x") {
		t.Errorf("current branch: %v\n%s", err, current.String())
	}
	if err := PrintReport(dir, "feature/x", &named); err != nil || named.String() != current.String() {
		t.Errorf("named branch: %v", err)
	}
	if err := PrintReport(dir, "feature/nope", &named); err == nil || err.Error() != "no report for feature/nope yet; reeve done writes it" {
		t.Errorf("no report: %v", err)
	}
}

func TestPrintableEscapesControlCharacters(t *testing.T) {
	t.Parallel()
	if got := printable("+a\x1b[2K\tb\n+c\r"); got != `+a\x1b[2K`+"\tb\n"+`+c\x0d` {
		t.Fatalf("got %q", got)
	}
}

func TestStepKey(t *testing.T) {
	t.Parallel()
	st := slots.Step{Slot: "test", Line: config.Line{Run: "go test ./..."}}
	inAPI, vet := st, st
	inAPI.Line.Dir, vet.Line.Run = "api", "go vet ./..."
	keys := map[string]bool{stepKey("1.0", st): true, stepKey("1.1", st): true, stepKey("1.0", inAPI): true, stepKey("1.0", vet): true}
	if len(keys) != 4 {
		t.Errorf("keys: %v", keys)
	}
	if !cacheable("test") || !cacheable("lint") || cacheable("audit") {
		t.Error("cacheable: test and lint only")
	}
}
