package done

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestDriftStep(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		drift  []reevesync.Drift
		err    error
		status Status
		note   string
	}{
		{"none", nil, nil, "", "none"},
		{"drift warns", []reevesync.Drift{{Problem: "no git hooks", Fix: "reeve init"}, {Problem: "plugin off", Fix: "enable it"}}, nil, Warning, "setup: 2 to fix"},
		{"an incomplete check counts", nil, errors.New("boom"), Warning, "setup: 1 to fix"},
	} {
		var s Step
		driftStep(&s, tc.drift, tc.err)
		if s.Status != tc.status || s.Note != tc.note {
			t.Errorf("%s: %+v", tc.name, s)
		}
	}
}

func TestPrintCheck(t *testing.T) {
	t.Parallel()
	got := printCheck([]Step{
		{Name: "secrets scan", Status: OK, Note: "3 file(s)", Output: "hidden"},
		{Name: "lint (make lint)", Status: Failed, Note: "exit 1", Output: "bad\nworse\n"},
		{Name: "drift", Status: Warning, Note: "setup: 1 to fix", Output: "x"},
	})
	want := "ok      secrets scan              0.0s  3 file(s)\n" +
		"failed  lint (make lint)          0.0s  exit 1\n  bad\n  worse\n" +
		"warning drift                     0.0s  setup: 1 to fix\n  x\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// --quiet, as the pre-commit hook runs it, prints the failures and counts
// the warnings in one line.
func TestPrintCheckQuiet(t *testing.T) {
	t.Parallel()
	ok := Step{Name: "secrets scan", Status: OK, Note: "3 file(s)"}
	failed := Step{Name: "lint (commands)", Status: Failed, Note: "exit 1", Output: "bad\n"}
	drift := Step{Name: "drift", Status: Warning, Note: "setup: 2 to fix", Output: "x\ny"}
	audit := Step{Name: "audit (go)", Status: NotBlocking, Note: "exit 1", Output: "vuln"}
	bare := Step{Name: "drift", Status: Warning}
	off := Step{Name: "secrets scan", Status: Skipped, Note: "no paths"}
	for _, tc := range []struct {
		name  string
		steps []Step
		want  string
	}{
		{"all pass, a skip says nothing", []Step{ok, off}, ""},
		{"a failure", []Step{ok, failed}, "failed  lint (commands)           0.0s  exit 1\n  bad\n"},
		{"one warning", []Step{ok, drift},
			"reeve check: 1 step warned (drift: setup: 2 to fix); run reeve check to see it\n"},
		{"a failure and warnings", []Step{failed, drift, audit},
			"failed  lint (commands)           0.0s  exit 1\n  bad\n" +
				"reeve check: 2 steps warned (drift: setup: 2 to fix; audit (go): exit 1); run reeve check to see them\n"},
		{"a warning without a note", []Step{bare},
			"reeve check: 1 step warned (drift); run reeve check to see it\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := printCheckQuiet(tc.steps); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

// Boundary: reeve check on a real repo. Its steps are fixed: lint is its one
// slot, so no audit.
func TestCheckRunsNoAudit(t *testing.T) {
	testenv.Integration(t)
	dir := testenv.Repo(t, map[string]string{".reeve/config.yaml": config.VersionLine() + `providers: [claude]
commands:
  lint: "true"
  audit: touch audit-ran
`})
	var out, errb bytes.Buffer
	Check(CheckOptions{Dir: dir, Stdout: &out, Stderr: &errb})
	var names []string
	for _, l := range strings.Split(out.String(), "\n") {
		if len(l) > 34 && l[0] != ' ' {
			names = append(names, strings.TrimSpace(l[8:34]))
		}
	}
	want := "lint (true)|secrets scan|drift"
	if got := strings.Join(names, "|"); got != want {
		t.Errorf("steps %q\n%s%s", got, out.String(), errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "audit-ran")); err == nil {
		t.Error("the audit ran")
	}
}
