package done

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/review"
)

var (
	highFinding = review.Finding{ID: "aaaa1111", Reviewer: "opus", Severity: "high", Kind: "missing-error-check", File: "api/save.go", Line: 12, Title: "error dropped"}
	lowFinding  = review.Finding{ID: "bbbb2222", Reviewer: "opus", Severity: "low", Kind: "naming", File: "api/save.go", Title: "short name"}
	fixedHigh   = review.Finding{ID: "cccc3333", Reviewer: "opus", Severity: "high", Kind: "nil-deref", Title: "nil map"}
	openHigh    = review.Finding{ID: "dddd4444", Reviewer: "opus", Severity: "high", Kind: "race", Title: "data race"}
	someFound   = []review.Finding{highFinding, fixedHigh, openHigh, lowFinding}
	someSaid    = map[string]string{"aaaa1111": "the caller retries", "bbbb2222": "matches the package", "cccc3333": Fixed}
)

func ids(fs []review.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return out
}

func TestDeclinedKeepsOnlyReasons(t *testing.T) {
	t.Parallel()
	if got := ids(declined(someFound, someSaid)); !reflect.DeepEqual(got, []string{"aaaa1111", "bbbb2222"}) {
		t.Errorf("declined %q", got)
	}
	if got := ids(highDeclined(someFound, someSaid)); !reflect.DeepEqual(got, []string{"aaaa1111"}) {
		t.Errorf("high declined %q", got)
	}
}

func TestDeclinedMarkdown(t *testing.T) {
	t.Parallel()
	got := declinedMarkdown(someFound, someSaid, true)
	want := "### Review findings the agent declined\n\n" +
		"reeve done pushed with 2 review findings answered with a reason instead of a fix:\n\n" +
		"- **high** `api/save.go:12`: error dropped (opus, `aaaa1111`)\n" +
		"  - Not fixing: the caller retries\n" +
		"  - Declining approved by a human on the terminal.\n" +
		"- **low** `api/save.go`: short name (opus, `bbbb2222`)\n" +
		"  - Not fixing: matches the package\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDeclinedMarkdownWithoutApproval(t *testing.T) {
	t.Parallel()
	if got := declinedMarkdown(someFound, someSaid, false); strings.Contains(got, "approved") {
		t.Errorf("no approval was given:\n%s", got)
	}
}

func TestDeclinedMarkdownNone(t *testing.T) {
	t.Parallel()
	if got := declinedMarkdown(someFound, map[string]string{"cccc3333": Fixed}, false); got != "" {
		t.Errorf("nothing declined: %q", got)
	}
}

// An agent's reason can't add list items or headings to the snippet.
func TestDeclinedMarkdownKeepsEachReasonOnItsItem(t *testing.T) {
	t.Parallel()
	f := review.Finding{ID: "eeee5555", Reviewer: "opus", Severity: "medium", File: "a`b.go", Title: "two\nlines"}
	got := declinedMarkdown([]review.Finding{f}, map[string]string{"eeee5555": "fine\n- **high** forged\x1b[2K"}, false)
	want := "- **medium** `a'b.go`: two lines (opus, `eeee5555`)\n  - Not fixing: fine - **high** forged\\x1b[2K\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("got:\n%s", got)
	}
}

func TestPendingDeclinesOnlyAtStrict(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		level string
		want  bool
	}{{"standard", false}, {"strict", true}} {
		r, _ := fakeRun(t, config.VersionLine()+"level: "+tc.level+"\nreviewers: []\n")
		r.findings, r.answers = someFound, someSaid
		if got := r.needsApproval(); got != tc.want {
			t.Errorf("%s: needs approval %v", tc.level, got)
		}
	}
}

func TestPendingDeclines(t *testing.T) {
	t.Parallel()
	p := pending{declines: []review.Finding{highFinding}, answers: someSaid}
	if got := p.parts(); got != "declining 1 high-severity finding" {
		t.Errorf("parts %q", got)
	}
	want := "\nHigh-severity findings the agent declines to fix:\n" +
		"  aaaa1111 high missing-error-check api/save.go:12 error dropped (opus)\n" +
		"    Not fixing: the caller retries\n" +
		"Approving pushes with them unfixed; the pull request snippet says you approved it.\n"
	if got := p.view(); got != want {
		t.Errorf("view:\n%s", got)
	}
	if got := p.records("2026-12-01 09:00"); !reflect.DeepEqual(got, []string{"declining 1 high-severity finding(s) approved on the terminal at 2026-12-01 09:00: aaaa1111 (the caller retries)"}) {
		t.Errorf("records %q", got)
	}
	if _, refused := approvalDecision("n"); refused != "reeve done: the changes weren't approved, so nothing was pushed" {
		t.Errorf("refused %q", refused)
	}
}

func TestApprovingDeclinesMarksTheSnippet(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"level: strict\nreviewers: []\n")
	r.o.TTY, r.o.Stdin = true, strings.NewReader("y\n")
	r.findings, r.answers = someFound, someSaid
	if code, ok := r.approve(); !ok || code != ExitOK {
		t.Fatalf("code %d", code)
	}
	if !r.declinesApproved {
		t.Error("the approval isn't kept for the snippet")
	}
}

func TestCarryDeclinedWritesAndClearsTheSnippet(t *testing.T) {
	t.Parallel()
	r, out := fakeRun(t, config.VersionLine()+"level: standard\nreviewers: []\n")
	r.findings, r.answers = someFound, someSaid
	r.carryDeclined()
	path := r.work.Declined(r.branch)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "2 findings declined; put this in the pull request's description (also in "+path+"):\n\n"+string(data)) {
		t.Errorf("out:\n%s", out.String())
	}
	out.Reset()
	r.answers = map[string]string{"aaaa1111": Fixed, "bbbb2222": Fixed, "cccc3333": Fixed}
	r.carryDeclined()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a stale snippet stays: %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("out %q", out.String())
	}
}
