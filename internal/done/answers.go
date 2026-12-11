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
	} `json:"reviewed"`
	Findings []review.Finding `json:"findings"`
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

// mergeFindings keeps earlier findings and adds new ones by id. A finding
// raised again, by its id or by naming it in Again, takes the earlier one's
// place and loses its answer: the reviewer rejected the "fixed" or the
// reason. A stored "no usable review" finding goes once its reviewer is
// readable. It returns the ids whose answers must go.
func mergeFindings(st *store, answers map[string]string, reviewed []review.Finding, readable map[string]bool) (cleared []string) {
	var keep []review.Finding
	at := map[string]int{}
	for _, f := range st.Findings {
		if !(review.Unusable(f) && readable[f.Reviewer]) {
			at[f.ID] = len(keep)
			keep = append(keep, f)
		}
	}
	raised := map[string]bool{}
	for _, f := range reviewed {
		id := raisedAs(f, at, raised)
		f.Again = ""
		i, ok := at[id]
		switch {
		case !ok:
			at[f.ID] = len(keep)
			keep = append(keep, f)
			continue
		case raised[id]:
			continue // raised twice in one review: the first stands
		}
		raised[id] = true
		f.ID, f.Rejected = id, keep[i].Rejected
		if a := answers[id]; a != "" {
			f.Rejected = a
			cleared = append(cleared, id)
		}
		keep[i] = f
	}
	st.Findings = review.Merge(keep)
	return cleared
}

// raisedAs is the earlier finding f raises again: the one Again names, if
// it is stored and not raised yet in this review, else f's own id.
func raisedAs(f review.Finding, at map[string]int, raised map[string]bool) string {
	if _, ok := at[f.Again]; ok && f.Again != "" && !raised[f.Again] {
		return f.Again
	}
	return f.ID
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
