package done

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// declined are the findings answered with a reason, not "fixed", in ranked order.
func declined(fs []review.Finding, answers map[string]string) []review.Finding {
	var out []review.Finding
	for _, f := range fs {
		if a := answers[f.ID]; a != "" && a != Fixed {
			out = append(out, f)
		}
	}
	return out
}

// severityLevel is high, medium or low: a severity reeve doesn't know
// ("critical", "blocker") counts as high, so it can't skip the approval.
func severityLevel(s string) string {
	if s == "medium" || s == "low" {
		return s
	}
	return "high"
}

// highDeclined are the declined findings of severity high: at strict the
// human approves declining them.
func highDeclined(fs []review.Finding, answers map[string]string) []review.Finding {
	var out []review.Finding
	for _, f := range declined(fs, answers) {
		if severityLevel(f.Severity) == "high" {
			out = append(out, f)
		}
	}
	return out
}

// declinedMarkdown is the pull request snippet for the declined findings,
// "" for none. approved says the human approved declining the high ones.
func declinedMarkdown(fs []review.Finding, answers map[string]string, approved bool) string {
	ds := declined(fs, answers)
	if len(ds) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("### Review findings the agent declined\n\n")
	fmt.Fprintf(&b, "reeve done pushed with %d review %s answered with a reason instead of a fix:\n\n",
		len(ds), textx.Plural(len(ds), "finding", "findings"))
	for _, f := range ds {
		fmt.Fprintf(&b, "- **%s** %s: %s (%s, `%s`)\n", f.Severity, codeSpan(place(f)), oneLine(f.Title), f.Reviewer, f.ID)
		fmt.Fprintf(&b, "  - Not fixing: %s\n", oneLine(answers[f.ID]))
		if approved && severityLevel(f.Severity) == "high" {
			b.WriteString("  - Declining approved by a human on the terminal.\n")
		}
	}
	return b.String()
}

// place is file:line, or the file alone, or "" for a finding on no file.
func place(f review.Finding) string {
	switch {
	case f.File == "":
		return ""
	case f.Line > 0:
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return f.File
}

// codeSpan puts a path in backticks, so Markdown in a file name stays text.
func codeSpan(s string) string {
	if s == "" {
		return "(no file)"
	}
	return "`" + strings.ReplaceAll(s, "`", "'") + "`"
}

// oneLine keeps reviewer and agent text on its list item.
func oneLine(s string) string {
	return printable(strings.Join(strings.Fields(s), " "))
}

// writeDeclined keeps the snippet for the pull request beside the report, or
// removes a stale one when nothing was declined. It returns the file's path,
// "" when there is none.
func (r *run) writeDeclined(text string) (string, error) {
	path := r.work.Declined(r.branch)
	if text == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return "", nil
	}
	if err := r.work.Ensure(); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, []byte(text), 0o644)
}

// carryDeclined prints, after the push, the snippet that tells the pull
// request's reviewers which findings the agent declined.
func (r *run) carryDeclined() {
	findings, answers := r.current()
	text := declinedMarkdown(findings, answers, r.declinesApproved)
	path, err := r.writeDeclined(text)
	if err != nil {
		fmt.Fprintf(r.o.Stderr, "reeve done: warning: the declined findings weren't kept for the pull request: %v\n", err)
	}
	if text == "" {
		return
	}
	n := len(declined(findings, answers))
	fmt.Fprintf(r.o.Stdout, "\nreeve done: %d %s declined; put this in the pull request's description", n, textx.Plural(n, "finding", "findings"))
	if path != "" {
		fmt.Fprintf(r.o.Stdout, " (also in %s)", path)
	}
	fmt.Fprintf(r.o.Stdout, ":\n\n%s\n", text)
}
