package done

import (
	"errors"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/review"
)

func TestApplyAnswer(t *testing.T) {
	t.Parallel()
	fs := []review.Finding{{ID: "a"}, {ID: "b"}}
	for _, tc := range []struct {
		name, id, text, said, stored string
	}{
		{"fixed in any case", "a", " Fixed \n", "fixed", Fixed},
		{"a reason is not fixing", "b", "  the test covers it ", "not fixing: the test covers it", "the test covers it"},
	} {
		answers := map[string]string{}
		said, err := applyAnswer(fs, answers, tc.id, tc.text, "feature/x")
		if err != nil || said != tc.said || answers[tc.id] != tc.stored {
			t.Errorf("%s: %q %q %v", tc.name, said, answers[tc.id], err)
		}
	}
	answers := map[string]string{}
	_, err := applyAnswer(fs, answers, "zz", "fixed", "feature/x")
	if !errors.Is(err, ErrUnknownFinding) || err.Error() != "unknown finding: no finding zz on feature/x; reeve done lists the findings, reeve report shows them all" || len(answers) != 0 {
		t.Errorf("unknown id: %v, %v", err, answers)
	}
	if knownFinding(fs, "zz") || !knownFinding(fs, "b") {
		t.Error("knownFinding")
	}
}
