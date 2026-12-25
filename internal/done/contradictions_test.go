package done

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func contradictionRun(kind string, answers map[string]string) (*run, *store) {
	r := &run{}
	r.settings = &config.Loaded{Settings: &config.Settings{}}
	r.settings.Decisions = []string{"DECISIONS.md"}
	st := &store{Findings: []review.Finding{{ID: "a1", Kind: kind, File: "db.go", Title: "uses Postgres"}}}
	r.findings, r.answers = st.Findings, answers
	return r, st
}

// Only the human waves off a contradiction; any other finding keeps to the
// agent's reason, as does a repo without decisions:.
func TestAskContradictions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, kind, answer string
		none               bool // no decisions: key
		want               string
	}{
		{"a reason waits", review.AgainstDecision, "it\nscales", false,
			"`db.go` goes against a decision: uses Postgres (finding a1). The agent's reason for leaving it: it scales"},
		{"fixed doesn't", review.AgainstDecision, Fixed, false, ""},
		{"nor no answer", review.AgainstDecision, "", false, ""},
		{"nor another kind", "bug", "no", false, ""},
		{"nor without decisions:", review.AgainstDecision, "no", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, _ := contradictionRun(tc.kind, map[string]string{"a1": tc.answer})
			if tc.none {
				r.settings.Decisions = nil
			}
			r.askContradictions()
			if got := askDetails(r.asks); got != tc.want {
				t.Errorf("got %q", got)
			}
		})
	}
}

// "fixed" counts once a review saw it and left it standing.
func TestSeenFixed(t *testing.T) {
	t.Parallel()
	fixed := map[string]string{"a1": Fixed}
	r, st := contradictionRun(review.AgainstDecision, fixed)
	if !r.unseenFix(st, fixed) {
		t.Fatal("no review saw it yet")
	}
	late := map[string]string{"a1": Fixed}
	r.holdLateFixes(st, map[string]string{}, late)
	if late["a1"] != "" {
		t.Error("an answer given while the reviewers ran counts at once")
	}
	if got := r.seenFixed(st, fixed, nil, false); len(got) != 0 {
		t.Errorf("no usable review: %v", got)
	}
	if got := r.seenFixed(st, fixed, []string{"a1"}, true); len(got) != 0 {
		t.Errorf("raised again: %v", got)
	}
	st.SeenFixed = r.seenFixed(st, fixed, nil, true)
	if r.unseenFix(st, fixed) {
		t.Error("the review left it standing")
	}
}

// Boundary: reeve done, answer and approve on a real repo with a reviewer
// that raises a contradiction as long as the code has it.
func TestContradiction(t *testing.T) {
	testenv.Integration(t)
	tmp := t.TempDir()
	brief, reviewer := filepath.Join(tmp, "brief"), filepath.Join(tmp, "review.sh")
	testenv.Write(t, reviewer, `cat > "`+brief+`"
if grep -q Postgres db.txt 2>/dev/null && ! grep -q "the human agreed" "`+brief+`"; then
  echo '[{"severity":"high","kind":"against-decision","file":"db.txt","title":"uses Postgres"}]'
else echo '[]'; fi
`)
	dir := session(t, config.VersionLine()+`providers: [claude]
decisions: [DECISIONS.md]
commands: {test: "true", lint: "true"}
reviewers:
  - {id: a, run: 'sh "`+reviewer+`"'}
`)
	commit := func(content string) {
		t.Helper()
		testenv.Write(t, filepath.Join(dir, "db.txt"), content)
		testenv.Git(t, dir, "add", ".")
		testenv.Git(t, dir, "commit", "-q", "-m", "db")
	}
	done := func(want int) string {
		t.Helper()
		os.Remove(brief)
		code, out, errs := runDone(t, dir)
		if code != want {
			t.Fatalf("exit %d, want %d\n%s\n%s", code, want, out, errs)
		}
		return out
	}
	id := review.NewID("a", "db.txt", "uses Postgres")
	answer := func(text string) {
		t.Helper()
		if _, err := Answer(AnswerOptions{Dir: dir, ID: id, Answer: text}); err != nil {
			t.Fatal(err)
		}
	}

	commit("Postgres\n")
	done(ExitFail)
	answer("fixed") // it isn't: nothing changed
	if out := done(ExitFail); !strings.Contains(out, "raised again; your answer was: fixed") {
		t.Errorf("a false \"fixed\" got through:\n%s", out)
	}

	answer("it scales")
	if out := done(ExitNeedsYou); !strings.Contains(out, "going against a decision") {
		t.Errorf("the agent's reason doesn't wait:\n%s", out)
	}
	var out bytes.Buffer
	if _, err := Approve(ApproveOptions{Dir: dir, TTY: true, Stdin: strings.NewReader("y\n"), Stdout: &out, Now: newFakeClock().now}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "The agent's reason for leaving it: it scales") {
		t.Errorf("the human doesn't see the reason:\n%s", out.String())
	}
	done(ExitOK)
	answer("another reason") // the yes was for the first one
	done(ExitNeedsYou)
	answer("it scales")
	commit("Postgres 18\n")
	done(ExitOK) // the reviewer hears that the human agreed

	commit("SQLite\n")
	answer("fixed")
	done(ExitOK)
	done(ExitOK)
	if _, err := os.Stat(brief); err == nil {
		t.Error("a seen fix is reviewed again")
	}
}
