package done

import (
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/review"
)

// reviewBrief gives the whole diff for a first review, else the change since
// the last review plus the earlier findings and answers. A nil brief comes
// with the reason there is nothing to review.
func (r *run) reviewBrief(st *store, answers map[string]string) (*review.Brief, string, error) {
	facts, base, err := r.reviewFacts(st, answers)
	if err != nil {
		return nil, "", err
	}
	kind, why := briefPlan(facts)
	if kind == briefNone {
		return nil, why, nil
	}
	if kind == briefFull {
		base = gitx.BranchRef(gitx.DefaultBranch)
	}
	diff, err := gitx.Diff(r.root, base, "HEAD")
	if err != nil {
		return nil, "", err
	}
	if kind == briefDelta && len(diff) == 0 {
		return nil, "no change since the last review", nil
	}
	b, err := r.brief()
	if err != nil {
		return nil, "", err
	}
	b.Diff = string(diff)
	if kind == briefFull && why == "" {
		return b, "", nil // a first review: nothing earlier
	}
	b.Earlier = r.earlier(st, answers)
	if kind == briefFull {
		r.notes = append(r.notes, "full review: "+why)
		return b, "", nil
	}
	// Ask only about the dependency files in the diff the reviewers see.
	since, err := gitx.DiffFiles(r.root, base, "HEAD")
	if err != nil {
		return nil, "", err
	}
	b.Dependencies, b.Delta = dependencyEdits(addedOrChanged(since)), true
	return b, "", nil
}

// reviewFacts are what briefPlan decides on.
type reviewFacts struct {
	changed          bool // the branch changes something against main
	reviewed         bool // there was a review
	carried          bool // what it covered could be put onto today's main
	sameReviewers    bool
	decisionsChanged bool // the decisions changed since, on main or here
	unseenFix        bool // no review saw a contradiction's "fixed" yet
}

// reviewFacts also gives the state last reviewed, on today's main, when it
// could be carried.
func (r *run) reviewFacts(st *store, answers map[string]string) (reviewFacts, string, error) {
	base, carried := r.reviewedOnMain(st)
	f := reviewFacts{
		unseenFix: r.unseenFix(st, answers),
		changed:   len(r.files) > 0, reviewed: st.Reviewed.Head != "", carried: carried,
		sameReviewers: strings.Join(st.Reviewed.Reviewers, "\n") == strings.Join(r.reviewerKeys(), "\n"),
	}
	if !carried {
		return f, "", nil
	}
	var err error
	f.decisionsChanged, err = r.decisionsChanged(st, base)
	return f, base, err
}

type briefKind int

const (
	briefNone briefKind = iota
	briefFull
	briefDelta
)

// briefPlan picks the review: none (why says so), the whole diff (why says
// why again, empty for a first review) or the delta since the last one.
func briefPlan(f reviewFacts) (briefKind, string) {
	switch {
	case !f.changed:
		return briefNone, "no change against main"
	case !f.reviewed:
		return briefFull, ""
	case !f.carried:
		return briefFull, "the last reviewed state couldn't be carried onto the new main"
	case !f.sameReviewers:
		return briefFull, "the reviewers changed since the last review"
	case f.decisionsChanged:
		return briefFull, "the decisions changed since the last review"
	case f.unseenFix:
		return briefFull, "code that went against a decision was answered fixed since the last review"
	}
	return briefDelta, ""
}

// reviewedOnMain replays the last reviewed work onto today's main (three-way
// merge, base: main at review time), so the delta survives a rebase. ok is
// false on a conflict or missing objects: then the whole diff is reviewed again.
// It is false, with no git call, without a change or an earlier review.
func (r *run) reviewedOnMain(st *store) (string, bool) {
	switch {
	case len(r.files) == 0 || st.Reviewed.Head == "":
		return "", false
	case st.Reviewed.Main == r.mainSHA:
		if !gitx.HasObject(r.root, st.Reviewed.Head+"^{tree}") {
			return "", false
		}
		return st.Reviewed.Head, true
	}
	tree, err := gitx.MergeTree(r.root, st.Reviewed.Main, r.mainSHA, st.Reviewed.Head)
	return tree, err == nil && tree != ""
}

func (r *run) earlier(st *store, answers map[string]string) []review.Answered {
	var out []review.Answered
	for _, f := range st.Findings {
		out = append(out, review.Answered{Finding: f, Answer: answers[f.ID], Agreed: r.agreed(f, answers[f.ID])})
	}
	return out
}
