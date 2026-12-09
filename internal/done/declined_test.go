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
}

func TestDeclinedMarkdown(t *testing.T) {
	t.Parallel()
	got := declinedMarkdown(someFound, someSaid)
	want := "### Review findings the agent declined\n\n" +
		"reeve done pushed with 2 review findings answered with a reason instead of a fix:\n\n" +
		"- **high** `api/save.go:12`: error dropped (opus, `aaaa1111`)\n" +
		"  - Not fixing: the caller retries\n" +
		"- **low** `api/save.go`: short name (opus, `bbbb2222`)\n" +
		"  - Not fixing: matches the package\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDeclinedMarkdownNone(t *testing.T) {
	t.Parallel()
	if got := declinedMarkdown(someFound, map[string]string{"cccc3333": Fixed}); got != "" {
		t.Errorf("nothing declined: %q", got)
	}
}

// An agent's reason can't add list items or headings to the snippet.
func TestDeclinedMarkdownKeepsEachReasonOnItsItem(t *testing.T) {
	t.Parallel()
	f := review.Finding{ID: "eeee5555", Reviewer: "opus", Severity: "medium", File: "a`b.go", Title: "two\nlines"}
	got := declinedMarkdown([]review.Finding{f}, map[string]string{"eeee5555": "fine\n- **high** forged\x1b[2K"})
	want := "- **medium** `a'b.go`: two lines (opus, `eeee5555`)\n  - Not fixing: fine - **high** forged\\x1b[2K\n"
	if !strings.HasSuffix(got, want) {
		t.Errorf("got:\n%s", got)
	}
}

// Declined findings go to the pull request's reviewers, not to an approval.
func TestDeclinesNeedNoApproval(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"reviewers: []\n")
	r.findings, r.answers = someFound, someSaid
	if r.needsApproval() {
		t.Error("declined findings ask for approval")
	}
}

func TestCarryDeclinedWritesAndClearsTheSnippet(t *testing.T) {
	t.Parallel()
	r, out := fakeRun(t, config.VersionLine()+"reviewers: []\n")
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
