package hook

import (
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/state"
)

// With approvals: session and a person to ask, deleting a test file main
// has waits for approval and the block names the command that asks for it
// in the session; otherwise it names reeve approve in the terminal.
func TestTestGuardInSession(t *testing.T) {
	t.Parallel()
	ask := state.SessionAsk{ID: "abc123", Summary: "approve on feature/x: deleting test file main_test.go",
		Command: "reeve approve --in-session --id abc123 --what 'approve on feature/x: deleting test file main_test.go' feature/x"}
	session := goodConfig + "approvals: session\n"
	for _, tc := range []struct {
		name    string
		cfg     string
		human   bool
		why     string
		session bool // the block names the in-session command
		waits   bool // the deletion was added to what waits
	}{
		{"session, a person to ask", session, true, "", true, true},
		{"approvals: ask", goodConfig, true, "", false, false},
		{"no person to ask", session, false, "", false, false},
		{"something only the terminal approves waits", session, true, "the change to Makefile only the human approves", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := testFacts(t, tc.cfg)
			f.sessAsk, f.sessWhy = ask, tc.why
			in := bashPayload(t, root, "rm main_test.go")
			in.HumanAsked = tc.human
			out := f.pre(in)
			if !denied(out) || !strings.Contains(out.Deny, "reeve approve --test-delete main_test.go feature/x") {
				t.Fatalf("want a deny naming the terminal command, got %+v", out)
			}
			if got := strings.Contains(out.Deny, "\n  "+ask.Command+"\n"); got != tc.session {
				t.Errorf("names the session command: %v, want %v: %q", got, tc.session, out.Deny)
			}
			if got := slices.Equal(f.waited, []string{"main_test.go"}); got != tc.waits {
				t.Errorf("waited %v", f.waited)
			}
		})
	}
}
