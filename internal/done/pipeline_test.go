package done

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/secrets"
	"github.com/sebastian-struecker/reeve/internal/slots"
)

func TestRefuse(t *testing.T) {
	t.Parallel()
	session := sessionFacts{branch: "feature/x", typ: "feature"}
	for _, tc := range []struct {
		name   string
		change func(*sessionFacts)
		want   string
	}{
		{"a clean session branch runs", func(*sessionFacts) {}, ""},
		{"a detached HEAD is refused", func(f *sessionFacts) { f.branch = "" }, "HEAD is detached; reeve done runs on a session branch"},
		{"an error reading the branch is returned", func(f *sessionFacts) { f.branch, f.branchErr = "", errors.New("not a git repository") }, "not a git repository"},
		{"main is refused", func(f *sessionFacts) { f.branch = "main" }, "you are on main; reeve done runs on a session branch (reeve start <slug> --type T)"},
		{"a branch without reeve-type is refused", func(f *sessionFacts) { f.branch, f.typ = "mine", "" }, "branch mine is not a reeve session (no reeve-type); start one with reeve start <slug> --type T, or make this one a session with reeve start --here --type T"},
		{"an error reading the type is returned", func(f *sessionFacts) { f.typErr = errors.New("bad config") }, "bad config"},
		{"redirected hooks are refused", func(f *sessionFacts) { f.hooksPath, f.unsetHooks = ".husky", "run git config --unset core.hooksPath" },
			"core.hooksPath is set (.husky), so git skips reeve's hooks in this clone; run git config --unset core.hooksPath, or go without them: reeve init --no-git-hooks"},
		{"a dirty tree lists every file", func(f *sessionFacts) {
			f.dirty = []gitx.Change{{Code: " M", Path: "README"}, {Code: "??", Path: "new.txt"}}
		}, "the working tree has uncommitted changes; commit them first:\n   M README\n  ?? new.txt"},
		{"an error reading the status is returned", func(f *sessionFacts) { f.dirtyErr = errors.New("no status") }, "no status"},
		{"redirected hooks come before a dirty tree", func(f *sessionFacts) {
			f.hooksPath, f.dirty = "x", []gitx.Change{{Code: "??", Path: "a"}}
		}, "core.hooksPath is set (x)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := session
			tc.change(&f)
			err := refuse(f)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.HasPrefix(err.Error(), tc.want)) {
				t.Errorf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestDraftOutcome(t *testing.T) {
	t.Parallel()
	notes, s := draftOutcome(false)
	if notes != nil || !reflect.DeepEqual(s, Step{Name: "push", Status: Skipped, Note: "--draft"}) {
		t.Errorf("nothing to approve: %q, %+v", notes, s)
	}
	if notes, _ := draftOutcome(true); len(notes) != 1 || notes[0] != "--draft: the changes needing approval weren't put up for it" {
		t.Errorf("approval needed: %q", notes)
	}
}

func TestVerdict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name              string
		failed, force     bool
		open, notBlocking int
		code              int
		notes, lines      []string
	}{
		{name: "all passed", code: ExitOK, lines: []string{"reeve done: the checks passed"}},
		{name: "a not-blocking failure passes", notBlocking: 2, code: ExitOK, lines: []string{"reeve done: the blocking checks passed (2 not blocking)"}},
		{name: "a failed step fails", failed: true, code: ExitFail},
		{name: "an open finding fails", open: 1, code: ExitFail},
		{name: "--force goes on past open findings", open: 2, force: true, code: ExitOK,
			notes: []string{"--force: went on with 2 unanswered findings"},
			lines: []string{"--force: going on with the findings unanswered", "reeve done: the checks passed"}},
		{name: "--force never goes past a failure", failed: true, open: 1, force: true, code: ExitFail},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, notes, lines := verdict(tc.failed, tc.open, tc.force, tc.notBlocking)
			if code != tc.code || !reflect.DeepEqual(notes, tc.notes) || !reflect.DeepEqual(lines, tc.lines) {
				t.Errorf("got %d %q %q", code, notes, lines)
			}
		})
	}
}

func TestFailureLines(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("line\n", maxOutputLines+2)
	got := failureLines([]Step{
		{Name: "rebase on main", Status: OK},
		{Name: "lint (commands)", Status: Failed, Note: "exit 3", Output: "bad style\n"},
		{Name: "audit (go)", Status: NotBlocking, Note: "exit 1"},
		{Name: "test (commands)", Status: Failed, Note: "exit 1", Output: long},
	})
	want := []string{
		"reeve done: lint (commands) failed: exit 3", "bad style",
		"reeve done: audit (go) failed, not blocking (" + slots.NotBlockingWhy + "): exit 1",
		"reeve done: test (commands) failed: exit 1", "… (2 lines cut)\n" + strings.TrimSuffix(strings.Repeat("line\n", maxOutputLines), "\n"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestCheapFailedLine(t *testing.T) {
	t.Parallel()
	const closing = "reeve done: the cheap stage failed, so no reviewer ran; fix it and rerun reeve done"
	for _, tt := range []struct {
		name  string
		steps []Step
		want  string
	}{
		{"only the reviewers failed: their own lines say it", []Step{{Name: "lint (go)", Status: OK}, {Name: "reviewers", Status: Failed}}, ""},
		{"a check failed", []Step{{Name: "lint (go)", Status: Failed}, {Name: "reviewers", Status: OK}}, closing},
		{"a check and the reviewers failed", []Step{{Name: "reviewers", Status: Failed}, {Name: "secrets scan", Status: Failed}}, closing},
		{"a not-blocking failure alone stops nothing", []Step{{Name: "audit (go)", Status: NotBlocking}, {Name: "reviewers", Status: Failed}}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := cheapFailedLine(tt.steps); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// A pending approval holds the pass line back for the approval step, which
// prints it after its own line.
func TestAwaitApproval(t *testing.T) {
	t.Parallel()
	pass := []string{"--force: going on with the findings unanswered", "reeve done: the checks passed"}
	for _, tc := range []struct {
		name      string
		lines     []string
		pending   bool
		now, held []string
	}{
		{"nothing pending prints the pass line now", pass, false, pass, nil},
		{"a pending approval holds the pass line and names the wait", pass, true,
			pass[:1], []string{"reeve done: the checks passed; the push waits for your approval"}},
		{"no line, nothing to hold", nil, true, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			now, held := holdPassLine(tc.lines, tc.pending)
			if !reflect.DeepEqual(now, tc.now) || !reflect.DeepEqual(held, tc.held) {
				t.Errorf("got %q, %q", now, held)
			}
		})
	}
}

func TestApprovalAhead(t *testing.T) {
	t.Parallel()
	if got := approvalAhead(nil, "fix/y"); got != nil {
		t.Errorf("nothing pending: %q", got)
	}
	want := []string{"The push will also need you: deleting 1 test file to approve. The human can run `reeve approve fix/y` now, while you fix the rest."}
	if got := approvalAhead(allItems(nil, []string{"a_test.go"}, nil), "fix/y"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	// A possible secret fails the run itself; its step says what to do.
	if got := approvalAhead(allItems(nil, []string{"a_test.go"}, []secrets.Hit{oneHit}), "fix/y"); !reflect.DeepEqual(got, want) {
		t.Errorf("with a secret: %q", got)
	}
	if got := approvalAhead(allItems(nil, nil, []secrets.Hit{oneHit}), "fix/y"); got != nil {
		t.Errorf("a secret alone: %q", got)
	}
}
