package done

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/review"
)

func TestMergeFindings(t *testing.T) {
	t.Parallel()
	old := review.Finding{ID: "old", Reviewer: "opus", Severity: "low", Title: "old"}
	answered := review.Finding{ID: "ans", Reviewer: "opus", Severity: "low", Title: "answered"}
	unusable := review.Finding{ID: "un", Reviewer: "opus", Kind: review.UnreadableKind, Title: "unreadable"}
	fresh := review.Finding{ID: "new", Reviewer: "opus", Severity: "high", Title: "new"}
	again := func(id string) review.Finding { f := fresh; f.Again = id; return f }
	cases := map[string]struct {
		stored, reviewed     []review.Finding
		answers              map[string]string
		readable             map[string]bool
		wantIDs, wantCleared []string
	}{
		"a re-raised finding loses its answer": {
			stored: []review.Finding{answered}, reviewed: []review.Finding{answered},
			answers: map[string]string{"ans": "fixed"}, wantIDs: []string{"ans"}, wantCleared: []string{"ans"},
		},
		"a re-raised unanswered finding clears nothing": {
			stored: []review.Finding{old}, reviewed: []review.Finding{old}, wantIDs: []string{"old"},
		},
		"earlier findings stay when not re-raised": {
			stored: []review.Finding{old}, reviewed: []review.Finding{fresh}, wantIDs: []string{"new", "old"},
		},
		"a finding naming an earlier one takes its place": {
			stored: []review.Finding{answered}, reviewed: []review.Finding{again("ans")},
			answers: map[string]string{"ans": "fixed"}, wantIDs: []string{"ans"}, wantCleared: []string{"ans"},
		},
		"a finding naming an unknown one is new": {
			stored: []review.Finding{old}, reviewed: []review.Finding{again("gone")}, wantIDs: []string{"new", "old"},
		},
		"two findings naming one earlier: the second keeps its own id": {
			stored: []review.Finding{old}, reviewed: []review.Finding{again("old"), {ID: "other", Again: "old", Title: "other"}},
			wantIDs: []string{"old", "other"},
		},
		"an unusable review goes once its reviewer is readable": {
			stored: []review.Finding{unusable, old}, readable: map[string]bool{"opus": true}, wantIDs: []string{"old"},
		},
		"an unusable review stays while its reviewer isn't readable": {
			stored: []review.Finding{unusable}, wantIDs: []string{"un"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := &store{Findings: tc.stored}
			cleared := mergeFindings(st, tc.answers, tc.reviewed, tc.readable)
			var ids []string
			for _, f := range st.Findings {
				ids = append(ids, f.ID)
			}
			if !reflect.DeepEqual(ids, tc.wantIDs) || !reflect.DeepEqual(cleared, tc.wantCleared) {
				t.Errorf("findings %v cleared %v, want %v and %v", ids, cleared, tc.wantIDs, tc.wantCleared)
			}
		})
	}
}

// A finding raised again carries the new text and the answer it rejected.
func TestMergeFindingsKeepsTheRejectedAnswer(t *testing.T) {
	t.Parallel()
	st := &store{Findings: []review.Finding{{ID: "ans", Title: "races", Detail: "first"}}}
	raised := review.Finding{ID: "x", Title: "still races", Detail: "the fix only moved it", Again: "ans"}
	mergeFindings(st, map[string]string{"ans": "fixed"}, []review.Finding{raised}, nil)
	want := review.Finding{ID: "ans", Title: "still races", Detail: "the fix only moved it", Rejected: "fixed"}
	if len(st.Findings) != 1 || st.Findings[0] != want {
		t.Fatalf("got %+v, want %+v", st.Findings, want)
	}
	// Raised again while unanswered, it keeps the answer it last rejected.
	mergeFindings(st, nil, []review.Finding{{ID: "ans", Title: "still races"}}, nil)
	if st.Findings[0].Rejected != "fixed" {
		t.Errorf("rejected answer lost: %+v", st.Findings[0])
	}
}

func TestPrintOpenShowsTheRejectedAnswer(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	raised := review.Finding{ID: "ans", Title: "races", Rejected: "fixed\nin  part"}
	printOpen(&b, []review.Finding{raised, {ID: "new", Title: "new"}})
	out := b.String()
	if !strings.Contains(out, raised.String()+"\n    raised again; your answer was: fixed in part\n") || strings.Count(out, "raised again") != 1 {
		t.Errorf("got:\n%s", out)
	}
}
