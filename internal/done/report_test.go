package done

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/review"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestReportGolden(t *testing.T) {
	t.Parallel()
	f := func(rv, sev, file string, line int, title, detail string) review.Finding {
		return review.Finding{ID: review.NewID(rv, file, title), Reviewer: rv, Severity: sev, Kind: "bug", File: file, Line: line, Title: title, Detail: detail}
	}
	fixedOne := f("opus", "high", "a.go", 3, "error ignored", "os.Remove's error is dropped.")
	notFixing := f("opus", "low", "b.go", 0, "slow loop", "")
	open := f("breaker", "medium", "c.go", 9, "off by one", "The test:\nfunc TestX(t *testing.T) {}")
	d := reportData{
		Branch: "feature/x", Level: "strict",
		Head: "0123456789abcdef", Main: "fedcba9876543210",
		When: time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC), Took: 61500 * time.Millisecond,
		Steps: []Step{
			{Name: "rebase on main", Status: OK, Took: 100 * time.Millisecond},
			{Name: "lint", Status: OK, Took: 2 * time.Second},
			{Name: "secrets scan", Status: Skipped, Note: "skipped by --skip-checks"},
			{Name: "review opus", Status: OK, Note: "2 findings", Took: 58 * time.Second},
			{Name: "test", Status: Failed, Note: "exit 1", Took: 12 * time.Second},
		},
		Findings:   review.Merge([]review.Finding{fixedOne, notFixing, open}),
		Answers:    map[string]string{fixedOne.ID: Fixed, notFixing.ID: "runs once at start"},
		HumanSkips: []string{"--skip-checks (human-only)"},
		Notes:      []string{"full review: the reviewers changed since the last review"},
		Drift:      []string{"the reeve plugin for Claude Code isn't enabled for this repo; fix: claude plugin install reeve@reeve --scope local"},
	}
	got := renderReport(d)
	golden := filepath.Join("testdata", "report.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("report differs from %s (rerun with -update to accept):\n%s", golden, got)
	}
	// Disagreements come before the open findings, and those before "fixed".
	i, j, k := strings.Index(got, "slow loop"), strings.Index(got, "off by one"), strings.Index(got, "error ignored")
	if !(i < j && j < k) {
		t.Fatalf("order: not fixing %d, open %d, fixed %d", i, j, k)
	}
}

func TestReportWithoutFindingsSaysPassed(t *testing.T) {
	t.Parallel()
	got := renderReport(reportData{Branch: "fix/y", Level: "standard", Steps: []Step{{Name: "lint", Status: OK}}})
	if !strings.Contains(got, "- Result: every step passed, every finding answered") || strings.Contains(got, "- Commit:") {
		t.Fatalf("report:\n%s", got)
	}
}
