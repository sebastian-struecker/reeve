package done

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/stacks"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// reviewers: the list, plus the breaker at strict.
func (r *run) reviewers() []config.Reviewer {
	list := append([]config.Reviewer(nil), r.settings.Reviewers...)
	if r.settings.Level.BreakerLens() && r.settings.Breaker.Run != "" {
		list = append(list, r.settings.Breaker)
	}
	return list
}

func (r *run) breakerMissing() bool {
	return r.settings.Level.BreakerLens() && r.settings.Breaker.Run == ""
}

// slowStage runs the reviewers and the tests at the same time. It returns
// the findings, whether every reviewer gave a usable review, and the ids of
// those that did. brief is nil when there is nothing to review (skip says why).
func (r *run) slowStage(brief *review.Brief, skip string) ([]review.Finding, bool, map[string]bool) {
	j := r.planReview(brief, skip)
	steps := parallel(slices.Concat(j.steps, r.testSteps())...)
	tampered := j.tampered()
	r.record(steps...)
	if tampered != nil {
		r.record(*tampered)
	}
	reviewSteps := steps[:len(j.steps)]
	ok, readable := j.outcome(reviewSteps, tampered == nil)
	if r.breakerMissing() {
		r.notes = append(r.notes, "level strict, but the settings have no breaker reviewer: it didn't run")
	}
	return review.Merge(j.found...), ok, readable
}

type reviewJobs struct {
	d       deps
	rvs     []config.Reviewer // the reviewers that run, one step each; nil when none runs
	steps   []func() Step     // the reviewers' steps, or one that says why none runs
	found   [][]review.Finding
	unread  []bool // no usable review: unreadable output, a timeout
	tree    string // the reviewers' worktree, "" when none
	cleanup func()
}

// planReview runs each reviewer in a throwaway worktree, or gives one skipped or failed step.
func (r *run) planReview(brief *review.Brief, skip string) *reviewJobs {
	j := &reviewJobs{d: r.d, cleanup: func() {}}
	rvs := r.reviewers()
	switch {
	case r.o.Skips.Review:
		j.steps = []func() Step{func() Step { return skipped("review", "--skip-review") }}
	case len(rvs) == 0:
		j.steps = []func() Step{func() Step { return Step{Name: "review", Status: Skipped, Note: "no reviewers in the config"} }}
	case brief == nil:
		j.steps = []func() Step{func() Step { return Step{Name: "review", Status: Skipped, Note: skip} }}
	default:
		wt, cleanup, err := r.reviewWorktree()
		if err != nil {
			cleanup()
			j.steps = []func() Step{func() Step {
				return Step{Name: "review", Status: Failed, Note: "can't make the reviewers' worktree", Output: err.Error()}
			}}
			break
		}
		j.tree, j.cleanup, j.rvs = wt, cleanup, rvs
		j.found, j.unread = make([][]review.Finding, len(rvs)), make([]bool, len(rvs))
		for i, rv := range rvs {
			b := *brief
			b.Lens = rv.Lens
			j.steps = append(j.steps, j.reviewStep(i, rv, b.Text()))
		}
	}
	return j
}

func (j *reviewJobs) reviewStep(i int, rv config.Reviewer, text string) func() Step {
	return func() Step {
		return j.d.step("review "+rv.ID, func(s *Step) {
			f, err := review.Run(j.tree, rv, text)
			if err != nil {
				s.Status, s.Note, s.Output = Failed, "the reviewer failed", err.Error()
				return
			}
			j.found[i] = f
			s.Note = fmt.Sprintf("%d %s", len(f), textx.Plural(len(f), "finding", "findings"))
			j.unread[i] = slices.ContainsFunc(f, review.Unusable)
		})
	}
}

// tampered removes the reviewers' worktree. A reviewer that changed the commit
// it reviewed can't be trusted with it; the throwaway worktree kept the branch safe.
func (j *reviewJobs) tampered() *Step {
	if j.tree == "" {
		return nil
	}
	defer j.cleanup()
	files, err := changedFiles(j.tree)
	if err == nil && len(files) == 0 {
		return nil
	}
	out := strings.Join(files, "\n")
	if err != nil {
		out = err.Error()
	}
	return &Step{Name: "review worktree", Status: Failed, Note: "a reviewer changed the files it reviewed; the review doesn't count", Output: out}
}

// outcome counts the review as done only when every reviewer gave a usable
// review and the tree is trusted; otherwise the next run reviews the same change again.
func (j *reviewJobs) outcome(steps []Step, trusted bool) (bool, map[string]bool) {
	ok := len(j.rvs) > 0 && trusted
	readable := map[string]bool{}
	for i, rv := range j.rvs {
		usable := steps[i].Status == OK && !j.unread[i]
		ok = ok && usable
		if usable {
			readable[rv.ID] = true
		}
	}
	return ok, readable
}

// testSteps runs the test steps one after another, or skips them all.
func (r *run) testSteps() []func() Step {
	return r.slotSteps("test", r.o.Skips.Tests, "--skip-tests")
}

// reviewerKeys include the run line and lens: when they change, the next review
// covers the whole diff.
func (r *run) reviewerKeys() []string {
	var keys []string
	for _, rv := range r.reviewers() {
		keys = append(keys, rv.ID+"|"+rv.Lens+"|"+rv.Run)
	}
	return keys
}

// brief has the task and the commit messages, but no diff.
func (r *run) brief() (*review.Brief, error) {
	log, err := gitx.Messages(r.root, gitx.BranchRef(gitx.DefaultBranch), "HEAD")
	if err != nil {
		return nil, err
	}
	slug := strings.TrimPrefix(r.branch, r.typ+"/")
	return &review.Brief{Branch: r.branch, Slug: slug, Type: r.typ, Commits: log,
		Dependencies: dependencyEdits(present(r.files))}, nil
}

// dependencyEdits are the dependency files among paths; deleting one adds no
// dependency, so callers pass the files the change keeps.
func dependencyEdits(paths []string) []string {
	var out []string
	for _, p := range paths {
		if stacks.IsDependencyFile(p) {
			out = append(out, p)
		}
	}
	return out
}

func present(files []gitx.FileStatus) []string {
	var out []string
	for _, f := range files {
		if f.Status != 'D' {
			out = append(out, f.Path)
		}
	}
	return out
}
