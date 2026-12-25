package review

import (
	"fmt"
	"strings"
)

type Brief struct {
	Branch, Slug, Type string
	Lens               string // general (default) or breaker
	Commits            string
	Diff               string
	Delta              bool // Diff is the change since the last review
	Earlier            []Answered
	Dependencies       []string // the dependency files the change edits
	Decisions          []string // main's decisions: paths, folders and globs
}

// Answered holds the builder's answer: "fixed", a reason for not fixing it, or
// "" when not answered yet.
type Answered struct {
	Finding
	Answer string
	Agreed bool // the human approved the reason for not fixing it
}

const generalLens = `Review this change as a careful senior engineer. Look for bugs, missing error handling, security problems, missing or weak tests, unclear code, and anything that goes against the repo's own conventions (read its CLAUDE.md or AGENTS.md if there is one).
Also flag workarounds that others will copy, because agents copy what the codebase shows:
- timing hacks: sleeps, timeouts, retries or animation-frame tricks that hide an ordering problem;
- new copies of deprecated or legacy patterns;
- workarounds justified only by a comment.
Flag comment noise, at low severity (comment-noise): comments that restate what the code says, narrate the change or its history ("now uses", "changed to", "added for"), or speak to the reviewer. A comment earns its place with a reason, a constraint or a surprising case. Ask for unclear code to be made clearer, not explained by a new comment.`

// typeAsks says what each task type asks of the change, with a finding kind
// per expectation.
var typeAsks = map[string]string{
	"feature": "This is a feature. Check that tests cover the new behaviour: at least one would fail without this change (untested-behaviour). Check that the change does what the task name and commits say, and no more (out-of-scope-change).",
	"fix":     "This is a fix. Check that a test reproduces the bug: it fails without the fix and passes with it. Name it, or report missing-regression-test. Check that the fix addresses the cause, not the symptom (symptom-fix), and look for the same bug elsewhere in the change's files.",
	"chore":   "This is a chore (refactor, dependencies, tooling, docs). It should not change behaviour; report any change in behaviour (behaviour-change). Tests should change only where the refactor needs it; a weakened or removed assertion is a finding (weak-test).",
}

// breakerFix is the breaker's extra line on a fix.
const breakerFix = "Start from the bug the fix targets: try variants of its input."

const breakerLens = `Try to break this change. Report only bugs you can prove: for each, describe the failing test that proves it (inputs, expected and actual result) and give the test code in the detail. You can't write files, so the test goes in the finding.`

var outputRules = `Reply with only a JSON array, no other text:
[{"severity": "high|medium|low", "kind": "<a kind below>", "file": "path/from/repo/root", "line": 12, "title": "one line", "detail": "what is wrong, why it matters, how to fix it"}]
kind is one of these; pick the closest, and other only when none fits:
` + kindList() + `Reply [] when you find nothing worth fixing.`

func (b Brief) Text() string {
	var s strings.Builder
	b.intro(&s)
	b.earlier(&s)
	b.dependencies(&s)
	b.decisions(&s)
	b.diff(&s)
	s.WriteString("\n" + outputRules + "\n")
	return s.String()
}

func (b Brief) intro(s *strings.Builder) {
	fmt.Fprintf(s, "You are reviewing a change on branch %s (task %q, type %s). Your working directory is the repo at the change's state: you can read any file in it, but you can't edit anything.\n\n", b.Branch, b.Slug, b.Type)
	s.WriteString(b.lensText())
	s.WriteString("\n\n")
	if strings.TrimSpace(b.Commits) != "" {
		s.WriteString("## Commit messages\n\n" + strings.TrimSpace(b.Commits) + "\n\n")
	}
	if b.Delta {
		s.WriteString("This change was reviewed before. The diff below holds only what changed since the last review.\n\n")
	}
}

// lensText is the lens with what the task type asks: the general lens
// gets the type's checks, the breaker only a fix's starting point.
func (b Brief) lensText() string {
	if b.Lens == "breaker" {
		if b.Type == "fix" {
			return breakerLens + "\n" + breakerFix
		}
		return breakerLens
	}
	if ask := typeAsks[b.Type]; ask != "" {
		return generalLens + "\n" + ask
	}
	return generalLens
}

func (b Brief) earlier(s *strings.Builder) {
	if len(b.Earlier) == 0 {
		return
	}
	s.WriteString("## Earlier findings and the builder's answers\n\n")
	for _, a := range b.Earlier {
		fmt.Fprintf(s, "- %s %s %s: %s\n", a.ID, place(a.Finding), a.Title, a.answerText())
	}
	s.WriteString("\nDon't repeat these. Report one again only if a \"fixed\" answer isn't true in the code, or a reason for not fixing doesn't hold: say why, and add \"again\": \"<its id>\" to that finding.\n\n")
}

func place(f Finding) string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return f.File
}

func (a Answered) answerText() string {
	switch {
	case a.Answer == "":
		return "not answered yet"
	case a.Answer == "fixed":
		return "fixed"
	case a.Agreed:
		return "not fixing: " + a.Answer + " (the human agreed, so this one is settled)"
	}
	return "not fixing: " + a.Answer
}

// dependencies asks the general lens about each new dependency; the audit
// checks the known advisories, this asks whether the repo needs it at all.
// A needed one is no finding: the diff already shows it, and an answer of
// "needed" only fills the declined list.
func (b Brief) dependencies(s *strings.Builder) {
	if len(b.Dependencies) == 0 || b.Lens == "breaker" {
		return
	}
	fmt.Fprintf(s, "## Dependency files\n\nThis change edits %s. Check each dependency it adds, and report one (new-dependency) only when the change doesn't need it, or the repo already has something that does the same job; say which. A dependency the change needs is no finding, nor is a changed version.\n\n", strings.Join(b.Dependencies, ", "))
}

// decisions asks the general lens to hold the change against what the human
// decided for the repo; reeve itself asks them about an edit to the files.
func (b Brief) decisions(s *strings.Builder) {
	if len(b.Decisions) == 0 || b.Lens == "breaker" {
		return
	}
	fmt.Fprintf(s, "## Decisions\n\nThe human decided what these files say: `%s` (paths, folders or globs from the repo root). Read those that exist, and report any code in this change that goes against an entry as against-decision, naming the entry. An edit to one of the files is no finding by itself: the human approves it.\n\n", strings.Join(b.Decisions, "`, `"))
}

func (b Brief) diff(s *strings.Builder) {
	if b.Delta {
		s.WriteString("## Diff since the last review\n\n")
	} else {
		s.WriteString("## Diff against main\n\n")
	}
	s.WriteString(b.Diff)
	if !strings.HasSuffix(b.Diff, "\n") {
		s.WriteString("\n")
	}
}
