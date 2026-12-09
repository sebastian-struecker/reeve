package done

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/slots"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// pipeline: rebase and read the changes, check and review them, then approve
// and push.
func (r *run) pipeline() int {
	r.removeStaleReviewTrees()
	if code, ok := r.prepare(); !ok {
		return code
	}
	if code, ok := r.checkAndReview(); !ok {
		return code
	}
	return r.finish()
}

// prepare rebases on main and reads what the branch changes; ok is false
// when the run stops with code.
func (r *run) prepare() (code int, ok bool) {
	if r.synced != nil {
		r.record(*r.synced)
	}
	r.preRebase, _ = gitx.RevParse(r.root, "HEAD")
	if s := r.step("rebase on main", r.rebase); s.Status == Failed {
		fmt.Fprintf(r.o.Stderr, "reeve done: %s\n", s.Output)
		return ExitFail, false
	}
	if err := r.readRebased(); err != nil {
		fmt.Fprintf(r.o.Stderr, "reeve done: %v\n", err)
		return ExitFail, false
	}
	if !r.o.Draft && !r.remoteReachable() {
		return ExitFail, false
	}
	return ExitOK, true
}

// readRebased reads main, HEAD and the steps that passed on HEAD's tree,
// then what the branch changes.
func (r *run) readRebased() error {
	var err error
	if r.mainSHA, err = gitx.RevParse(r.root, gitx.BranchRef(gitx.DefaultBranch)); err != nil {
		return err
	}
	if r.headSHA, err = gitx.RevParse(r.root, "HEAD"); err != nil {
		return err
	}
	tree, err := gitx.TreeOf(r.root, "HEAD")
	if err != nil {
		return err
	}
	r.passes = openPassCache(r.work.Passed(r.branch), tree)
	if r.mainSHA != r.loadedMain {
		return fmt.Errorf("%s moved while reeve done read its settings; rerun reeve done", gitx.DefaultBranch)
	}
	for _, record := range []func() error{r.recordChanges, r.recordTestDeletes, r.recordApprovals} {
		if err := record(); err != nil {
			return err
		}
	}
	r.read = true
	return nil
}

// checkAndReview runs the cheap stage and the review.
func (r *run) checkAndReview() (code int, ok bool) {
	if !r.cheapStage() {
		r.reportFailures()
		if l := cheapFailedLine(r.steps); l != "" {
			fmt.Fprintln(r.o.Stderr, l)
		}
		if !r.o.Draft {
			printLines(r.o.Stdout, approvalAhead(r.waiting(), r.branch))
		}
		return ExitFail, false
	}
	code, err := r.reviewAndAnswers()
	if err != nil {
		fmt.Fprintf(r.o.Stderr, "reeve done: %v\n", err)
		return ExitFail, false
	}
	return code, code == ExitOK
}

// finish approves and pushes; --draft does none.
func (r *run) finish() int {
	if r.o.Draft {
		notes, s := draftOutcome(r.needsApproval())
		r.notes = append(r.notes, notes...)
		r.record(s)
		fmt.Fprintln(r.o.Stdout, "reeve done: draft, so nothing was pushed")
		return ExitOK
	}
	if r.needsApproval() {
		return r.waitForYou()
	}
	return r.pushApproved()
}

// pushApproved pushes, with the report's lines for what the human approved.
func (r *run) pushApproved() int {
	r.approvals = approvedRecords(r.pendingItems(), r.approved)
	return r.push()
}

// draftOutcome is what --draft records in place of the approval and the push.
func draftOutcome(needsApproval bool) ([]string, Step) {
	var notes []string
	if needsApproval {
		notes = append(notes, "--draft: the changes needing approval weren't put up for it")
	}
	return notes, Step{Name: "push", Status: Skipped, Note: "--draft"}
}

// reviewAndAnswers runs the slow stage (a delta on a rerun), stores the
// findings and checks that every one has an answer.
func (r *run) reviewAndAnswers() (int, error) {
	if err := r.reviewAndStore(); err != nil {
		return ExitFail, err
	}
	failed := anyFailed(r.steps)
	r.reportFailures()
	open := unanswered(r.findings, r.answers)
	printOpen(r.o.Stdout, open)
	code, notes, lines := verdict(failed, len(open), r.o.Skips.Force, len(stepsWith(r.steps, NotBlocking)))
	r.notes = append(r.notes, notes...)
	lines, r.held = awaitApproval(lines, code == ExitOK && !r.o.Draft && r.needsApproval())
	if code != ExitOK && !r.o.Draft {
		lines = append(lines, approvalAhead(r.waiting(), r.branch)...)
	}
	for _, l := range lines {
		fmt.Fprintln(r.o.Stdout, l)
	}
	return code, nil
}

// approvalAhead names what a failed run will still need approved, so the
// human can approve it now, while the agent fixes the rest.
func approvalAhead(waiting []item, branch string) []string {
	if len(waiting) == 0 {
		return nil
	}
	return []string{fmt.Sprintf("The push will also need you: %s to approve. %s", parts(waiting), approveAheadHint(branch))}
}

func approveAheadHint(branch string) string {
	return fmt.Sprintf("The human can run `reeve approve %s` now, while you fix the rest.", branch)
}

// reviewAndStore runs the reviewers and the tests, and stores the findings.
func (r *run) reviewAndStore() error {
	st, err := loadStore(r.work, r.branch)
	if err != nil {
		return err
	}
	answers, err := loadAnswers(r.work, r.branch)
	if err != nil {
		return err
	}
	brief, skip, err := r.reviewBrief(st, answers)
	if err != nil {
		return err
	}
	found, reviewed, readable := r.slowStage(brief, skip)
	return r.saveFindings(st, answers, found, reviewed, readable)
}

// verdict is the exit code once the slow stage ran, with the report's notes
// and stdout's lines. --force goes on past open findings, never past a failure.
func verdict(failed bool, open int, force bool, notBlocking int) (code int, notes, lines []string) {
	if open > 0 && force && !failed {
		notes = append(notes, fmt.Sprintf("--force: went on with %d unanswered %s", open, textx.Plural(open, "finding", "findings")))
		lines = append(lines, "--force: going on with the findings unanswered")
		open = 0
	}
	if failed || open > 0 {
		return ExitFail, notes, lines
	}
	// "the checks", not "every step": the approval and the push are still to come.
	last := "reeve done: the checks passed"
	if notBlocking > 0 {
		last = fmt.Sprintf("reeve done: the blocking checks passed (%d not blocking)", notBlocking)
	}
	return ExitOK, notes, append(lines, last)
}

// awaitApproval holds the pass line back for the approval step to print, and
// says on it that the push still waits, so the step's line comes before the
// verdict and "Needs you" follows it.
func awaitApproval(lines []string, pending bool) (now, held []string) {
	if !pending || len(lines) == 0 {
		return lines, nil
	}
	last := len(lines) - 1
	return slices.Clone(lines[:last]), []string{lines[last] + "; the push waits for your approval"}
}

// saveFindings writes the store with the answers that still hold; reviewed
// marks the change as reviewed.
func (r *run) saveFindings(st *store, answers map[string]string, found []review.Finding, reviewed bool, readable map[string]bool) error {
	cleared := mergeFindings(st, answers, found, readable)
	if reviewed {
		st.Reviewed.Head, st.Reviewed.Main, st.Reviewed.Reviewers = r.headSHA, r.mainSHA, r.reviewerKeys()
	}
	if err := state.WriteJSON(r.work.Review(r.branch), st); err != nil {
		return err
	}
	answers, err := clearAnswers(r.work, r.branch, cleared)
	if err != nil {
		return err
	}
	r.findings, r.answers = st.Findings, answers
	return nil
}

func printOpen(w io.Writer, open []review.Finding) {
	if len(open) == 0 {
		return
	}
	fmt.Fprintf(w, "\n%d %s to answer:\n", len(open), textx.Plural(len(open), "finding", "findings"))
	for _, f := range open {
		fmt.Fprintf(w, "  %s\n", f)
	}
	fmt.Fprintln(w, `Answer each: reeve answer <id> fixed|"reason for not fixing"`)
}

const maxOutputLines = 40

func (r *run) reportFailures() {
	for _, l := range failureLines(r.steps) {
		fmt.Fprintln(r.o.Stderr, l)
	}
}

// cheapFailedLine closes a failed cheap stage. When the reviewers step is
// the only failure, its own lines already say no reviewer can run, and
// "no reviewer ran" after them would read as a second problem.
func cheapFailedLine(steps []Step) string {
	for _, s := range steps {
		if s.Status == Failed && s.Name != "reviewers" {
			return "reeve done: the cheap stage failed, so no reviewer ran; fix it and rerun reeve done"
		}
	}
	return ""
}

// failureLines name each failed step, a not-blocking one too, with the end of its output.
func failureLines(steps []Step) []string {
	var out []string
	for _, s := range steps {
		if s.Status != Failed && s.Status != NotBlocking {
			continue
		}
		what := "failed"
		if s.Status == NotBlocking {
			what = "failed, not blocking (" + slots.NotBlockingWhy + ")"
		}
		out = append(out, fmt.Sprintf("reeve done: %s %s: %s", s.Name, what, s.Note))
		if t := tail(s.Output, maxOutputLines); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// tail returns the last n lines of s, marking a cut.
func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return fmt.Sprintf("… (%d lines cut)\n%s", len(lines)-n, strings.Join(lines[len(lines)-n:], "\n"))
}
