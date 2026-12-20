package done

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/state"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

type reportData struct {
	Branch     string
	Head, Main string
	When       time.Time
	Took       time.Duration
	Steps      []Step
	Findings   []review.Finding // ranked
	Answers    map[string]string
	HumanSkips []string // the human-only skip flags used
	Approvals  []string // what the approvals given with reeve approve covered
	Notes      []string
	Drift      []string // how the repo is behind this reeve, each with its fix
	Commands   []string // the branch's changes to the command lines, not-blocking audits
}

func (d reportData) result() string {
	var parts []string
	if failed := stepsWith(d.Steps, Failed); len(failed) > 0 {
		parts = append(parts, "failed: "+strings.Join(failed, ", "))
	}
	if n := len(unanswered(d.Findings, d.Answers)); n > 0 {
		parts = append(parts, fmt.Sprintf("%d %s to answer", n, textx.Plural(n, "finding", "findings")))
	}
	if stoppedForApproval(d.Steps) {
		parts = append(parts, "not pushed: waiting for your approval")
	}
	notBlocking := stepsWith(d.Steps, NotBlocking)
	switch {
	case len(parts) > 0:
	case len(notBlocking) == 0:
		parts = append(parts, "every step passed, every finding answered")
	default:
		parts = append(parts, "every blocking step passed, every finding answered")
	}
	if len(notBlocking) > 0 {
		parts = append(parts, "not blocking: "+strings.Join(notBlocking, ", "))
	}
	return strings.Join(parts, "; ")
}

// renderReport writes Markdown, disagreements first; step times are in the checks table.
func renderReport(d reportData) string {
	var b strings.Builder
	writeHeader(&b, d)
	notFixing, open, fixed := d.findingGroups()
	writeFindings(&b, "Disagreements (not fixing)", notFixing, d.Answers)
	writeFindings(&b, "To answer", open, d.Answers)
	writeFindings(&b, "Fixed", fixed, d.Answers)
	writeChecks(&b, d.Steps)
	writeList(&b, "Commands", "", d.Commands)
	writeList(&b, "Skips", "None.", append(slices.Clone(d.HumanSkips), skippedLines(d.Steps)...))
	writeList(&b, "Approvals", "None.", d.Approvals)
	writeList(&b, "Drift", "None: this repo is in step with this reeve.", d.Drift)
	writeList(&b, "Notes", "", d.Notes)
	return b.String()
}

func writeHeader(b *strings.Builder, d reportData) {
	fmt.Fprintf(b, "# reeve done: %s\n\n", d.Branch)
	fmt.Fprintf(b, "- When: %s (took %.1fs)\n", d.When.Format("2006-01-02 15:04"), d.Took.Seconds())
	if d.Head != "" {
		fmt.Fprintf(b, "- Commit: %s on main %s\n", short(d.Head), short(d.Main))
	}
	fmt.Fprintf(b, "- Result: %s\n", d.result())
}

func (d reportData) findingGroups() (notFixing, open, fixed []review.Finding) {
	for _, f := range d.Findings {
		switch a := d.Answers[f.ID]; a {
		case "":
			open = append(open, f)
		case Fixed:
			fixed = append(fixed, f)
		default:
			notFixing = append(notFixing, f)
		}
	}
	return notFixing, open, fixed
}

func writeFindings(b *strings.Builder, title string, fs []review.Finding, answers map[string]string) {
	fmt.Fprintf(b, "\n## %s\n\n", title)
	if len(fs) == 0 {
		b.WriteString("None.\n")
		return
	}
	for _, f := range fs {
		fmt.Fprintf(b, "- %s\n", f)
		if f.Rejected != "" {
			fmt.Fprintf(b, "  - Raised again against the earlier answer: %s\n", oneLine(f.Rejected))
		}
		if a := answers[f.ID]; a != "" && a != Fixed {
			fmt.Fprintf(b, "  - Not fixing: %s\n", a)
		}
		if f.Detail != "" {
			fmt.Fprintf(b, "  - %s\n", strings.ReplaceAll(f.Detail, "\n", "\n    "))
		}
	}
}

func writeChecks(b *strings.Builder, steps []Step) {
	b.WriteString("\n## Checks\n\n| Step | Result | Time | Note |\n|---|---|---|---|\n")
	for _, s := range steps {
		fmt.Fprintf(b, "| %s | %s | %.1fs | %s |\n", s.Name, s.Status, s.Took.Seconds(), strings.ReplaceAll(s.Note, "|", `\|`))
	}
	for _, s := range steps {
		if (s.Status == Failed || s.Status == NotBlocking) && strings.TrimSpace(s.Output) != "" {
			fmt.Fprintf(b, "\n### %s: output\n\n```\n%s\n```\n", s.Name, textx.Tail(s.Output, maxOutputLines))
		}
	}
}

// writeList says none for no items, or leaves the section out when none is "".
func writeList(b *strings.Builder, title, none string, items []string) {
	if len(items) == 0 && none == "" {
		return
	}
	fmt.Fprintf(b, "\n## %s\n\n", title)
	if len(items) == 0 {
		b.WriteString(none + "\n")
	}
	for _, it := range items {
		fmt.Fprintf(b, "- %s\n", it)
	}
}

// stoppedForApproval: the approval step waits for the human, so nothing was
// pushed.
func stoppedForApproval(steps []Step) bool {
	s, ok := stepNamed(steps, approvalStep)
	return ok && s.Status == Wait
}

func skippedLines(steps []Step) []string {
	var out []string
	for _, s := range steps {
		if s.Status == Skipped {
			out = append(out, s.Name+": "+s.Note)
		}
	}
	return out
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// current gives the stored findings and answers when the run stopped before the review.
func (r *run) current() ([]review.Finding, map[string]string) {
	findings, answers := r.findings, r.answers
	if answers == nil {
		if st, err := loadStore(r.work, r.branch); err == nil {
			findings = st.Findings
		}
		answers, _ = loadAnswers(r.work, r.branch)
	}
	return findings, answers
}

// reportNotes are the notes, and one for signed approvals left out.
func (r *run) reportNotes() []string {
	if !r.signedOut {
		return r.notes
	}
	return append(slices.Clip(r.notes), "signed approvals left out: main isn't known to be the remote's main (see sync main); approvals made in the terminal or the session still count")
}

func (r *run) writeReport(started time.Time, code int) {
	findings, answers := r.current()
	drift := reevesync.ReportLines(r.root, r.settings)
	d := reportData{
		Branch: r.branch, Head: r.headSHA, Main: r.mainSHA,
		When: started, Took: r.d.now().Sub(started), Steps: r.steps,
		Findings: findings, Answers: answers, HumanSkips: r.o.Skips.lines(), Approvals: approvedRecords(r.items(), r.approved), Notes: r.reportNotes(),
		Drift: drift, Commands: r.commandLines(),
	}
	path := r.work.Report(r.branch)
	err := r.work.Ensure()
	if err == nil {
		err = state.WriteJSON(r.work.Outcome(r.branch), state.Outcome{State: d.outcome(code), Head: r.headSHA})
	}
	if err == nil {
		err = os.WriteFile(path, []byte(renderReport(d)), 0o644)
	}
	if err != nil {
		fmt.Fprintf(r.o.Stderr, "reeve done: the report wasn't written: %v\n", err)
		return
	}
	fmt.Fprint(r.o.Stdout, d.findingsLine())
	fmt.Fprintf(r.o.Stdout, "Report: %s\n", path)
}

// outcome is how the run ended in a few words, for reeve status.
func (d reportData) outcome(code int) string {
	failed := stepsWith(d.Steps, Failed)
	open := len(unanswered(d.Findings, d.Answers))
	findings := fmt.Sprintf("%d %s", open, textx.Plural(open, "finding", "findings"))
	push, pushed := stepNamed(d.Steps, "push")
	switch {
	case code == ExitNeedsYou:
		return "waiting for your approval"
	case len(failed) > 0:
		return "failed: " + strings.Join(failed, ", ")
	case pushed && push.Status == OK && open > 0: // --force
		return "pushed with " + findings + " unanswered (--force)"
	case open > 0:
		return findings + " to answer"
	case code != ExitOK:
		return "failed"
	case pushed && push.Status == OK:
		return "pushed"
	case pushed && push.Status == Skipped:
		return "passed, not pushed (" + push.Note + ")"
	}
	return "passed"
}

func stepNamed(steps []Step, name string) (Step, bool) {
	for _, s := range steps {
		if s.Name == name {
			return s, true
		}
	}
	return Step{}, false
}

// findingsLine counts the findings by answer, or is empty without any.
func (d reportData) findingsLine() string {
	if len(d.Findings) == 0 {
		return ""
	}
	notFixing, open, fixed := d.findingGroups()
	return fmt.Sprintf("Findings: %d (%d to answer, %d not fixing, %d fixed)\n", len(d.Findings), len(open), len(notFixing), len(fixed))
}

// PrintReport is reeve report [branch]: its last done report, the current branch by default.
func PrintReport(dir, branch string, w io.Writer) error {
	if branch == "" {
		b, err := gitx.CurrentBranch(dir)
		if errors.Is(err, gitx.ErrDetached) {
			return errors.New("HEAD is detached; name the branch: reeve report <branch>")
		} else if err != nil {
			return err
		}
		branch = b
	}
	work, err := state.Open(dir)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(work.Report(branch))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no report for %s yet; reeve done writes it", branch)
	}
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
