package done

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// Fixed answers a fixed finding; any other answer is the reason it wasn't fixed.
const Fixed = "fixed"

// store is the branch's review state, .git/reeve/review-<branch>.json. reeve start
// removes it, so a reused branch name starts fresh.
type store struct {
	// Reviewed is the last fully reviewed state; empty when never reviewed.
	Reviewed struct {
		Head      string   `json:"head"`
		Main      string   `json:"main"`
		Reviewers []string `json:"reviewers"`
		Decisions []string `json:"decisions,omitempty"` // main's decisions: then
	} `json:"reviewed"`
	Findings []review.Finding `json:"findings"`
	// SeenFixed are the ids seenFixed keeps.
	SeenFixed []string `json:"seen_fixed,omitempty"`
}

// loadStore returns an empty store when the file is missing.
func loadStore(w *state.WorkDir, branch string) (*store, error) {
	st := &store{}
	if _, err := state.ReadJSON(w.Review(branch), st); err != nil {
		return nil, err
	}
	return st, nil
}

func loadAnswers(w *state.WorkDir, branch string) (map[string]string, error) {
	answers := map[string]string{}
	if _, err := state.ReadJSON(w.Answers(branch), &answers); err != nil {
		return nil, err
	}
	return answers, nil
}

var ErrUnknownFinding = errors.New("unknown finding")

type AnswerOptions struct {
	Dir    string
	ID     string
	Answer string // "fixed" or a reason
}

// Answer is reeve answer <id> fixed|"reason".
func Answer(o AnswerOptions) (string, error) {
	root, err := gitx.RepoRoot(o.Dir)
	if err != nil {
		return "", err
	}
	branch, err := gitx.CurrentBranch(root)
	if errors.Is(err, gitx.ErrDetached) {
		return "", errors.New("HEAD is detached; reeve answer runs on a session branch")
	} else if err != nil {
		return "", err
	}
	w, err := state.Open(root)
	if err != nil {
		return "", err
	}
	st, err := loadStore(w, branch)
	if err != nil {
		return "", err
	}
	return answerFinding(w, branch, st, o)
}

// answerFinding records the answer in the branch's answers file.
func answerFinding(w *state.WorkDir, branch string, st *store, o AnswerOptions) (string, error) {
	// An unknown id is reported before an unreadable answers file.
	answers, err := loadAnswers(w, branch)
	if err != nil && knownFinding(st.Findings, o.ID) {
		return "", err
	}
	said, err := applyAnswer(st.Findings, answers, o.ID, o.Answer, branch)
	if err != nil {
		return "", err
	}
	if err := state.WriteJSON(w.Answers(branch), answers); err != nil {
		return "", err
	}
	return said, nil
}

func knownFinding(fs []review.Finding, id string) bool {
	return slices.ContainsFunc(fs, func(f review.Finding) bool { return f.ID == id })
}

// normalAnswer trims the answer and spells "fixed" in any case as Fixed.
func normalAnswer(text string) string {
	a := strings.TrimSpace(text)
	if strings.EqualFold(a, Fixed) {
		return Fixed
	}
	return a
}

// applyAnswer records text as the answer to finding id, "fixed" in any case
// as Fixed, and says what was recorded.
func applyAnswer(findings []review.Finding, answers map[string]string, id, text, branch string) (string, error) {
	if !knownFinding(findings, id) {
		return "", fmt.Errorf("%w: no finding %s on %s; reeve done lists the findings, reeve report shows them all", ErrUnknownFinding, id, branch)
	}
	a := normalAnswer(text)
	answers[id] = a
	if a == Fixed {
		return "fixed", nil
	}
	return "not fixing: " + a, nil
}

// mergeFindings keeps earlier findings and adds new ones. A finding raised
// again takes the earlier one's place, keeping its id, and loses its
// answer: the reviewer rejected the "fixed" or the reason. A stored "no
// usable review" finding goes once its reviewer is readable. It returns the
// ids whose answers must go.
func mergeFindings(st *store, answers map[string]string, reviewed []review.Finding, readable map[string]bool) (cleared []string) {
	var keep []review.Finding
	for _, f := range st.Findings {
		if !(review.Unusable(f) && readable[f.Reviewer]) {
			keep = append(keep, f)
		}
	}
	stored := indexStored(keep)
	raised := map[int]bool{}
	for _, f := range reviewed {
		i := stored.raisedAs(f, raised)
		f.Again = ""
		switch {
		case i < 0:
			keep = append(keep, f)
			continue
		case raised[i]:
			continue // raised twice in one review: the first stands
		}
		raised[i] = true
		f.ID, f.Rejected = keep[i].ID, keep[i].Rejected
		if a := answers[f.ID]; a != "" {
			f.Rejected = a
			cleared = append(cleared, f.ID)
		}
		keep[i] = f
	}
	st.Findings = review.Merge(keep)
	return cleared
}

// storedIndex finds the stored findings, before this review adds any, by id
// and by reviewer, file and title: a finding raised again keeps its first
// id but takes the new title, which a later review may repeat.
type storedIndex struct {
	found       []review.Finding
	byID, byKey map[string]int
}

func indexStored(fs []review.Finding) storedIndex {
	x := storedIndex{found: fs, byID: map[string]int{}, byKey: map[string]int{}}
	for i, f := range fs {
		x.byID[f.ID], x.byKey[findingKey(f)] = i, i
	}
	return x
}

func findingKey(f review.Finding) string { return f.Reviewer + "\x00" + f.File + "\x00" + f.Title }

// raisedAs is the index of the stored finding f raises again, -1 for none.
// Again counts only for the same reviewer's usable finding not yet raised
// in this review; else f matches by its id, then by its title.
func (x storedIndex) raisedAs(f review.Finding, raised map[int]bool) int {
	if i, ok := x.byID[f.Again]; f.Again != "" && ok && !raised[i] &&
		x.found[i].Reviewer == f.Reviewer && !review.Unusable(x.found[i]) {
		return i
	}
	if i, ok := x.byID[f.ID]; ok {
		return i
	}
	if i, ok := x.byKey[findingKey(f)]; ok {
		return i
	}
	return -1
}

// clearAnswers re-reads the file, so a reeve answer given while the reviewers ran isn't lost.
func clearAnswers(w *state.WorkDir, branch string, ids []string) (map[string]string, error) {
	answers, err := loadAnswers(w, branch)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return answers, nil
	}
	for _, id := range ids {
		delete(answers, id)
	}
	return answers, state.WriteJSON(w.Answers(branch), answers)
}

func unanswered(fs []review.Finding, answers map[string]string) []review.Finding {
	var out []review.Finding
	for _, f := range fs {
		if answers[f.ID] == "" {
			out = append(out, f)
		}
	}
	return out
}
