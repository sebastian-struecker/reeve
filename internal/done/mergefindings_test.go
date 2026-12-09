package done

import (
	"reflect"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/review"
)

func TestMergeFindings(t *testing.T) {
	t.Parallel()
	old := review.Finding{ID: "old", Reviewer: "opus", Severity: "low", Title: "old"}
	answered := review.Finding{ID: "ans", Reviewer: "opus", Severity: "low", Title: "answered"}
	unusable := review.Finding{ID: "un", Reviewer: "opus", Kind: review.UnreadableKind, Title: "unreadable"}
	fresh := review.Finding{ID: "new", Reviewer: "opus", Severity: "high", Title: "new"}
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
