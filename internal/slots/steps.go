package slots

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
)

// Step is one command line of a slot, run by sh in its folder.
type Step struct {
	Slot string // test, lint or audit
	Line config.Line

	NotBlocking bool // set by Plan: its failure is shown but doesn't fail the run
	Added       bool // set by Plan: the branch's config has the line and main's doesn't
}

// Name is like "test (go test ./...)" or "test (web: npm test)".
func (s Step) Name() string {
	return fmt.Sprintf("%s (%s)", s.Slot, s.Line)
}

// ForArgs: extra arguments target main's lines, so the lines a branch adds sit
// out a run with arguments, unless main has none; held counts them.
func ForArgs(steps []Step, args []string) (out []Step, held int) {
	if len(args) == 0 || !slices.ContainsFunc(steps, func(s Step) bool { return !s.Added }) {
		return steps, 0
	}
	for _, s := range steps {
		if s.Added {
			held++
			continue
		}
		out = append(out, s)
	}
	return out, held
}

// runnable is what a run with args runs. Main's lines in a deleted folder go
// first, so that the arguments then go to the branch's lines when no line of
// main's is left.
func runnable(steps []Step, args []string, gone func(dir string) bool) (run, skipped []Step, held int) {
	run, skipped = withoutGone(steps, gone)
	run, held = ForArgs(run, args)
	return run, skipped, held
}

// withoutGone sets aside main's lines whose folder the branch removed: they
// can't run. A line the branch adds runs even then, and fails.
func withoutGone(steps []Step, gone func(dir string) bool) (out, skipped []Step) {
	for _, s := range steps {
		if !s.Added && gone(s.Line.Dir) {
			skipped = append(skipped, s)
			continue
		}
		out = append(out, s)
	}
	return out, skipped
}

// Steps are slot's command lines, in the config's order.
func Steps(s *config.Settings, slot string) []Step {
	var out []Step
	for _, line := range s.Commands.Of(slot) {
		out = append(out, Step{Slot: slot, Line: line})
	}
	return out
}

func (s Step) Run(root string, args []string, st Streams) (code int, signaled bool, err error) {
	return runx.Shell(filepath.Join(root, filepath.FromSlash(s.Line.Dir)), s.Line.Run+runx.QuoteArgs(args), st)
}

// RunSteps is reeve test, lint and audit: it never stops at a failure. Args
// need a single step. A lone blocking step's exit code passes through;
// otherwise any blocking failure gives 1.
func (e *Env) RunSteps(slot string, args []string, st Streams) (int, error) {
	if e.BranchErr != nil {
		fmt.Fprintf(st.Stderr, "reeve %s: this branch's %s doesn't load, so the lines it adds don't run: %v\n", slot, config.ConfigPath, e.BranchErr)
	}
	if e.Branch != nil {
		if added, waits := e.Settings.Commands.AddedIn(e.Branch.Commands, slot, e.gone); waits && len(added) > 0 {
			fmt.Fprintf(st.Stderr, "reeve %s: the %d line(s) this branch adds run once merged: it also changes main's commands.%s\n", slot, len(added), slot)
		}
	}
	steps, gone, held := runnable(e.Plan(slot), args, e.gone)
	for _, s := range gone {
		fmt.Fprintf(st.Stderr, "reeve %s: skipped %s: %s/ is gone on this branch\n", slot, s.Name(), s.Line.Dir)
	}
	if held > 0 {
		fmt.Fprintf(st.Stderr, "reeve %s: extra arguments go to main's lines; the %d this branch adds don't run\n", slot, held)
	}
	switch {
	case len(steps) == 0 && len(gone) > 0:
		return 0, nil
	case len(steps) == 0:
		return 0, ErrNotSet{slot}
	case len(steps) > 1 && len(args) > 0:
		return 0, fmt.Errorf("commands.%s has %d lines; extra arguments need exactly one", slot, len(steps))
	}
	return e.runSelected(slot, steps, args, st)
}

func (e *Env) runSelected(slot string, steps []Step, args []string, st Streams) (int, error) {
	single := len(steps) == 1
	var failed, notBlocking []string
	for _, s := range steps {
		if !single {
			fmt.Fprintln(st.Stdout, "reeve "+slot+": "+s.Name())
		}
		code, signaled, err := s.Run(e.Root, args, st)
		switch {
		case err != nil && single:
			return 0, fmt.Errorf("%s: %w", s.Name(), err)
		case err != nil && s.NotBlocking:
			notBlocking = append(notBlocking, fmt.Sprintf("%s (%v)", s.Name(), err))
		case err != nil:
			failed = append(failed, fmt.Sprintf("%s (%v)", s.Name(), err))
		case signaled, code != 0 && single && !s.NotBlocking:
			return code, nil
		case code == 0:
		case s.NotBlocking:
			notBlocking = append(notBlocking, fmt.Sprintf("%s (exit %d)", s.Name(), code))
		default:
			failed = append(failed, fmt.Sprintf("%s (exit %d)", s.Name(), code))
		}
	}
	for _, l := range stepsSummary(slot, failed, notBlocking, single) {
		fmt.Fprintln(st.Stderr, l)
	}
	if len(failed) > 0 {
		return 1, nil
	}
	return 0, nil
}

// stepsSummary is what reeve test, lint and audit print on stderr after the
// steps. A lone step's own output already shows its failure.
func stepsSummary(slot string, failed, notBlocking []string, single bool) []string {
	var lines []string
	if len(notBlocking) > 0 {
		lines = append(lines, fmt.Sprintf("reeve %s: failed, not blocking (%s): %s", slot, NotBlockingWhy, strings.Join(notBlocking, ", ")))
	}
	if len(failed) > 0 && !single {
		lines = append(lines, fmt.Sprintf("reeve %s: failed: %s", slot, strings.Join(failed, ", ")))
	}
	return lines
}

// Plan asks git what the worktree changed against main, for the audit.
func (e *Env) Plan(slot string) []Step {
	files, err := gitx.WorktreeChanges(e.Root, gitx.BranchRef(gitx.DefaultBranch))
	return Plan(PlanInput{Settings: e.Settings.Settings, Branch: e.Branch, Gone: e.gone, Changed: ChangedPaths(files), ChangedUnknown: err != nil}, slot)
}
