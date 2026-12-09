package done

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

var (
	oneAsk       = []ask{{Part: "the change to Makefile", Detail: "Makefile changed on this branch, and main's test (make) run it"}}
	approvals    = config.VersionLine() + "level: standard\nreviewers: []\n"
	approvalsOff = config.VersionLine() + "approvals: off\nreviewers: []\n"
)

func TestNeedsApproval(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		config string
		set    func(*run)
		want   bool
		parts  string // what the approval names; "" skips the check
	}{
		{"nothing pending", approvals, func(*run) {}, false, ""},
		{"asks", approvals, func(r *run) { r.asks = oneAsk }, true, ""},
		{"test deletions", approvals, func(r *run) { r.testDeletes = []string{"a_test.go"} }, true, ""},
		{"approvals off", approvalsOff, func(r *run) {
			r.asks, r.testDeletes = oneAsk, []string{"a_test.go"}
		}, false, ""},
		{"approvals off still asks a strict decline", approvalsOff + "level: strict\n", func(r *run) {
			r.findings = []review.Finding{{ID: "f1", Severity: "high"}}
			r.answers = map[string]string{"f1": "not worth it"}
		}, true, ""},
		{"the branch turning approvals off still asks", approvals, func(r *run) {
			off, _ := approvalsAsk(config.ApprovalsAsk, config.ApprovalsOff)
			r.asks, r.testDeletes = []ask{off}, []string{"a_test.go"}
		}, true, "turning approvals off and deleting 1 test file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, _ := fakeRun(t, tc.config)
			tc.set(r)
			if got := r.needsApproval(); got != tc.want {
				t.Errorf("needsApproval() = %v, want %v", got, tc.want)
			}
			if got := r.pending().parts(); tc.parts != "" && got != tc.parts {
				t.Errorf("parts() = %q, want %q", got, tc.parts)
			}
		})
	}
}

// Boundary: git, which recordApprovals reads main through. With approvals:
// off what it would ask goes into the report's notes.
func TestRecordApprovalsNotesWhenOff(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	r := openRun(t, approvalsOff)
	r.testDeletes = []string{"a_test.go"}
	if err := r.recordApprovals(); err != nil {
		t.Fatal(err)
	}
	want := []string{"this branch deletes 1 test file main has, not asked (approvals: off): a_test.go"}
	if !reflect.DeepEqual(r.notes, want) {
		t.Errorf("notes %q", r.notes)
	}
}

func TestUnaskedNotes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		asks    []ask
		deletes []string
		want    []string
	}{
		{"nothing", nil, nil, nil},
		{"asks", oneAsk, nil, []string{
			"changes to what the checks run, not asked (approvals: off): Makefile changed on this branch, and main's test (make) run it"}},
		{"test deletions", nil, []string{"a_test.go", "b_test.go"}, []string{
			"this branch deletes 2 test files main has, not asked (approvals: off): a_test.go, b_test.go"}},
		{"both", oneAsk, []string{"a_test.go"}, []string{
			"changes to what the checks run, not asked (approvals: off): Makefile changed on this branch, and main's test (make) run it",
			"this branch deletes 1 test file main has, not asked (approvals: off): a_test.go"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := unaskedNotes(tc.asks, tc.deletes); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestPendingParts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		p    pending
		want string
	}{
		{"an ask", pending{asks: oneAsk}, "the change to Makefile"},
		{"an ask and test deletions", pending{asks: oneAsk, testDeletes: []string{"a_test.go"}}, "the change to Makefile and deleting 1 test file"},
		{"test deletions", pending{testDeletes: []string{"a_test.go", "b_test.go"}}, "deleting 2 test files"},
	} {
		if got := tc.p.parts(); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

func TestPendingView(t *testing.T) {
	t.Parallel()
	got := pending{asks: oneAsk}.view()
	want := "\nChanges to what the checks run:\n  Makefile changed on this branch, and main's test (make) run it\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := (pending{testDeletes: []string{"x/a_test.go\x1b"}}).view(); got != "\nTest files main has that this branch deletes or renames away:\n  x/a_test.go\\x1b\n" {
		t.Errorf("test deletions: %q", got)
	}
	if got := (pending{}).view(); got != "" {
		t.Errorf("nothing pending: %q", got)
	}
}

func TestApprovalDecision(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, answer string
		status       Status
		refused      string
	}{
		{"yes approves", "y", OK, ""},
		{"no refuses the changes", "n", Failed, "reeve done: the changes weren't approved, so nothing was pushed"},
		{"anything else is a no", "", Failed, "reeve done: the changes weren't approved, so nothing was pushed"},
	} {
		s, refused := approvalDecision(tc.answer)
		if s.Status != tc.status || s.Name != "approval" || refused != tc.refused {
			t.Errorf("%s: %+v, %q", tc.name, s, refused)
		}
	}
}

func TestPendingRecords(t *testing.T) {
	t.Parallel()
	got := pending{asks: oneAsk}.records("2026-12-01 09:00")
	want := []string{
		"changes to what the checks run approved on the terminal at 2026-12-01 09:00: Makefile changed on this branch, and main's test (make) run it",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
	got = pending{testDeletes: []string{"a_test.go"}}.records("2026-12-01 09:00")
	if want := []string{"deleting 1 test file approved on the terminal at 2026-12-01 09:00: a_test.go"}; !reflect.DeepEqual(got, want) {
		t.Errorf("test deletions: %q", got)
	}
}

func TestApproveWithoutATerminalHandsOver(t *testing.T) {
	t.Parallel()
	r, out := fakeRun(t, approvals)
	r.asks = oneAsk
	if code, ok := r.approve(); ok || code != ExitNeedsYou {
		t.Fatalf("code %d", code)
	}
	if want := "Needs you: the change to Makefile to approve. Run `reeve done` in your terminal.\n"; !strings.HasSuffix(out.String(), want) {
		t.Errorf("out %q", out.String())
	}
	if s := r.steps[0]; s.Name != "approval" || s.Status != Wait || s.Note != "needs a terminal" {
		t.Errorf("step %+v", s)
	}
}

func TestApproveOnATerminal(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, answer string
		code         int
		approvals    int
	}{
		{"yes records the approval", "y\n", ExitOK, 1},
		{"no stops the push", "n\n", ExitFail, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, out := fakeRun(t, approvals)
			r.o.TTY, r.o.Stdin = true, strings.NewReader(tc.answer)
			clock := newFakeClock()
			r.d.now = clock.now
			r.asks = oneAsk
			code, _ := r.approve()
			if code != tc.code || len(r.approvals) != tc.approvals || !strings.Contains(out.String(), "Approve the change to Makefile? [y/N] ") {
				t.Errorf("code %d, approvals %q\n%s", code, r.approvals, out.String())
			}
		})
	}
}

// Without a terminal the step's line comes first, then the held verdict, then
// "Needs you", so the verdict isn't followed by more step lines.
func TestNeedsYouText(t *testing.T) {
	t.Parallel()
	s := Step{Name: "approval", Status: Wait, Note: "needs a terminal"}
	held := []string{"reeve done: the checks passed; the push waits for your approval"}
	for _, tc := range []struct {
		name string
		held []string
		want string
	}{
		{"with the verdict", held, "wait    approval                  0.0s  needs a terminal\n" + held[0] + "\n" +
			"Needs you: deleting 1 test file to approve. Run `reeve done` in your terminal.\n"},
		{"nothing held", nil, "wait    approval                  0.0s  needs a terminal\n" +
			"Needs you: deleting 1 test file to approve. Run `reeve done` in your terminal.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := needsYouText(s, tc.held, "deleting 1 test file"); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}
