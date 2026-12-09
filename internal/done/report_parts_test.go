package done

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/review"
)

func TestWriteHeader(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	d := reportData{Branch: "fix/x", Level: "strict", When: time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC), Took: 1500 * time.Millisecond}
	writeHeader(&b, d)
	want := "# reeve done: fix/x\n\n- When: 2026-12-01 09:30 (took 1.5s)\n- Level: strict\n- Result: every step passed, every finding answered\n"
	if b.String() != want {
		t.Errorf("no head:\n%s", b.String())
	}
	b.Reset()
	d.Head, d.Main = "0123456789abcdef", "fedcba9876543210"
	writeHeader(&b, d)
	if !strings.Contains(b.String(), "- Commit: 0123456 on main fedcba9\n") {
		t.Errorf("with head:\n%s", b.String())
	}
}

func TestFindingGroups(t *testing.T) {
	t.Parallel()
	a, b, c := review.Finding{ID: "a"}, review.Finding{ID: "b"}, review.Finding{ID: "c"}
	d := reportData{Findings: []review.Finding{a, b, c}, Answers: map[string]string{"a": Fixed, "c": "on purpose"}}
	notFixing, open, fixed := d.findingGroups()
	if !reflect.DeepEqual(notFixing, []review.Finding{c}) || !reflect.DeepEqual(open, []review.Finding{b}) || !reflect.DeepEqual(fixed, []review.Finding{a}) {
		t.Errorf("not fixing %v, open %v, fixed %v", notFixing, open, fixed)
	}
}

func TestFindingsLine(t *testing.T) {
	t.Parallel()
	a, b, c, e := review.Finding{ID: "a"}, review.Finding{ID: "b"}, review.Finding{ID: "c"}, review.Finding{ID: "e"}
	tests := []struct {
		name string
		d    reportData
		want string
	}{
		{"no findings", reportData{}, ""},
		{"two open, one not fixing, one fixed", reportData{
			Findings: []review.Finding{a, b, c, e},
			Answers:  map[string]string{"a": Fixed, "c": "on purpose"},
		}, "Findings: 4 (2 to answer, 1 not fixing, 1 fixed)\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.d.findingsLine(); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWriteFindings(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	writeFindings(&b, "Fixed", nil, nil)
	if b.String() != "\n## Fixed\n\nNone.\n" {
		t.Errorf("none: %q", b.String())
	}
	b.Reset()
	f := review.Finding{ID: "f1", File: "a.go", Title: "t", Detail: "one\ntwo"}
	writeFindings(&b, "Disagreements", []review.Finding{f}, map[string]string{"f1": "by design"})
	want := "\n## Disagreements\n\n- " + f.String() + "\n  - Not fixing: by design\n  - one\n    two\n"
	if b.String() != want {
		t.Errorf("got %q\nwant %q", b.String(), want)
	}
}

func TestWriteChecks(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	writeChecks(&b, []Step{
		{Name: "lint", Status: OK, Took: time.Second, Note: "a|b"},
		{Name: "test", Status: Failed, Output: "boom\n"},
		{Name: "audit", Status: Failed},
	})
	out := b.String()
	for _, want := range []string{"| lint | ok | 1.0s | a\\|b |", "| test | failed | 0.0s |  |", "### test: output\n\n```\nboom"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "### audit") {
		t.Errorf("a failure without output got an output block:\n%s", out)
	}
}

func TestWriteList(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		none  string
		items []string
		want  string
	}{
		{"None.", nil, "\n## T\n\nNone.\n"},
		{"", nil, ""},
		{"None.", []string{"a", "b"}, "\n## T\n\n- a\n- b\n"},
		{"", []string{"a"}, "\n## T\n\n- a\n"},
	} {
		var b strings.Builder
		writeList(&b, "T", tc.none, tc.items)
		if b.String() != tc.want {
			t.Errorf("writeList(%q, %q) = %q, want %q", tc.none, tc.items, b.String(), tc.want)
		}
	}
}

func TestReportLines(t *testing.T) {
	t.Parallel()
	steps := []Step{
		{Name: "lint", Status: OK},
		{Name: "review", Status: Skipped, Note: "--skip-review"},
		{Name: "test", Status: Failed},
	}
	if got := skippedLines(steps); !reflect.DeepEqual(got, []string{"review: --skip-review"}) {
		t.Errorf("skippedLines = %q", got)
	}
	if skippedLines(nil) != nil {
		t.Error("nothing in, nothing out")
	}
}

// The result line names what failed and what may fail.
func TestReportResult(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		steps []Step
		want  string
	}{
		{"all passed", []Step{{Name: "lint (go)", Status: OK}}, "every step passed, every finding answered"},
		{"not blocking", []Step{{Name: "audit (go)", Status: NotBlocking}},
			"every blocking step passed, every finding answered; not blocking: audit (go)"},
		{"a skip", []Step{{Name: "review", Status: Skipped, Note: "--skip-review"}},
			"every step passed, every finding answered"},
		{"failed", []Step{{Name: "test (go)", Status: Failed}},
			"failed: test (go)"},
		{"failed push", []Step{{Name: "lint (go)", Status: OK}, {Name: "push", Status: Failed}},
			"failed: push"},
		{"approval waits", []Step{{Name: "test files", Status: Wait}, {Name: approvalStep, Status: Wait}},
			"not pushed: waiting for your approval"},
		{"approved on the terminal", []Step{{Name: "test files", Status: Wait}, {Name: approvalStep, Status: OK}},
			"every step passed, every finding answered"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := (reportData{Steps: tc.steps}).result(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// The outcome reeve status shows says whether the run pushed, waits or failed.
func TestReportOutcome(t *testing.T) {
	t.Parallel()
	ok := Step{Name: "lint (go)", Status: OK}
	for _, tc := range []struct {
		name     string
		code     int
		steps    []Step
		findings []review.Finding
		want     string
	}{
		{"pushed", ExitOK, []Step{ok, {Name: "push", Status: OK}}, nil, "pushed"},
		{"no remote", ExitOK, []Step{ok, {Name: "push", Status: Skipped, Note: "no remote"}}, nil, "passed, not pushed (no remote)"},
		{"waits", ExitNeedsYou, []Step{ok, {Name: approvalStep, Status: Wait}}, nil, "waiting for your approval"},
		{"refused", ExitFail, []Step{ok, {Name: approvalStep, Status: Failed}}, nil, "not approved"},
		{"forced", ExitOK, []Step{ok, {Name: "push", Status: OK}}, []review.Finding{{ID: "a"}}, "pushed with 1 finding unanswered (--force)"},
		{"failed", ExitFail, []Step{{Name: "test (go)", Status: Failed}}, nil, "failed: test (go)"},
		{"findings", ExitFail, []Step{ok}, []review.Finding{{ID: "a"}, {ID: "b"}}, "2 findings to answer"},
		{"stopped without a step", ExitFail, nil, nil, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := (reportData{Steps: tc.steps, Findings: tc.findings}).outcome(tc.code); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
