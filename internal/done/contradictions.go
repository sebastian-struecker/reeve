package done

import (
	"fmt"
	"slices"

	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// A finding that the change goes against a decision isn't the agent's to
// wave off: its reason for not fixing one waits for the human, and its
// "fixed" counts only once a review saw it and didn't raise the finding again.

func (r *run) contradicts(f review.Finding) bool {
	return len(r.settings.Decisions) > 0 && f.Kind == review.AgainstDecision
}

// contradictionAsk is ok when the agent answered f with a reason.
func (r *run) contradictionAsk(f review.Finding, answer string) (ask, bool) {
	if !r.contradicts(f) || answer == "" || answer == Fixed {
		return ask{}, false
	}
	return signableAsk("going against a decision", fmt.Sprintf("%s goes against a decision: %s (finding %s). The agent's reason for leaving it: %s",
		codeSpan(f.File), oneLine(f.Title), f.ID, oneLine(answer))), true
}

// askContradictions adds them to what waits, once the answers are known.
func (r *run) askContradictions() {
	var asks []ask
	for _, f := range r.findings {
		if a, ok := r.contradictionAsk(f, r.answers[f.ID]); ok {
			asks = append(asks, a)
		}
	}
	r.asks = append(r.asks, asks...)
	if !r.settings.Approvals.Asks() {
		r.notes = append(r.notes, unaskedNotes(asks, nil)...)
	}
}

// agreed: the human approved the agent's reason for not fixing f.
func (r *run) agreed(f review.Finding, answer string) bool {
	a, ok := r.contradictionAsk(f, answer)
	if !ok {
		return false
	}
	_, ok = state.Holding(r.approved, askItems([]ask{a})[0])
	return ok
}

// unseenFix: a contradiction is answered "fixed" and no review saw that yet.
func (r *run) unseenFix(st *store, answers map[string]string) bool {
	return slices.ContainsFunc(st.Findings, func(f review.Finding) bool {
		return r.contradicts(f) && answers[f.ID] == Fixed && !slices.Contains(st.SeenFixed, f.ID)
	})
}

// seenFixed are the contradictions whose "fixed" a review left standing:
// shown are the answers the review saw, cleared those it rejected.
func (r *run) seenFixed(st *store, shown map[string]string, cleared []string, reviewed bool) []string {
	var out []string
	for _, f := range st.Findings {
		seen := slices.Contains(st.SeenFixed, f.ID) || reviewed && shown[f.ID] == Fixed
		if r.contradicts(f) && seen && !slices.Contains(cleared, f.ID) {
			out = append(out, f.ID)
		}
	}
	return out
}

// holdLateFixes leaves a "fixed" given while the reviewers ran open in this
// run; the next one has it reviewed.
func (r *run) holdLateFixes(st *store, shown, answers map[string]string) {
	for _, f := range st.Findings {
		if r.contradicts(f) && answers[f.ID] == Fixed && shown[f.ID] != Fixed && !slices.Contains(st.SeenFixed, f.ID) {
			delete(answers, f.ID)
		}
	}
}
