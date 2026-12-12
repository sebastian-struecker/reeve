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
		name     string
		cfg      string
		human    bool
		blocks   bool // the provider blocks before a call and reports after
		detached bool
		why      string
		session  bool // the block names the in-session command
		waits    bool // the deletion was added to what waits
	}{
		{"session, a person to ask", session, true, true, false, "", true, true},
		{"approvals: ask", goodConfig, true, true, false, "", false, false},
		{"no person to ask", session, false, true, false, "", false, false},
		{"a provider that can't block", session, true, false, false, "", false, false},
		{"detached HEAD", session, true, true, true, "", false, false},
		{"something only the terminal approves waits", session, true, true, false, "the change to Makefile only the human approves", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := testFacts(t, tc.cfg)
			f.sessAsk, f.sessWhy, f.detached = ask, tc.why, tc.detached
			in := bashPayload(t, root, "rm main_test.go")
			if !tc.blocks {
				in = fakeCall(in)
			}
			in.HumanAsked = tc.human
			out := f.pre(in)
			reason := out.Deny // a provider that can't block gets the reason as context
			if !tc.blocks {
				reason = context(out)
			}
			if !strings.Contains(reason, "reeve approve --test-delete main_test.go") {
				t.Fatalf("want a block naming the terminal command, got %+v", out)
			}
			if got := strings.Contains(reason, "\n  "+ask.Command+"\n(Or they run `reeve approve --test-delete main_test.go feature/x`"); got != tc.session {
				t.Errorf("names the session command: %v, want %v: %q", got, tc.session, reason)
			}
			if tc.why != "" && !strings.Contains(reason, " Not in this session: "+tc.why+".") {
				t.Errorf("doesn't say why not in the session: %q", reason)
			}
			if got := slices.Equal(f.waited, []string{"main_test.go"}); got != tc.waits {
				t.Errorf("waited %v", f.waited)
			}
		})
	}
}

// Several files read as several, and the agent isn't told to stop when it
// may ask.
func TestReasonTestDeleteSession(t *testing.T) {
	t.Parallel()
	ask := state.SessionAsk{Summary: "s", Command: "reeve approve --in-session --id i --what s b"}
	got := reasonTestDeleteSession([]string{"a_test.go", "b_test.go"}, []string{"a_test.go", "b_test.go"}, "b", ask)
	for _, want := range []string{"this takes away 2 test files main has", "say why they should go", "you may delete them",
		"(Or they run `reeve approve --test-delete a_test.go --test-delete b_test.go b` in their terminal.)"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	if strings.Contains(got, "and stop") {
		t.Errorf("tells the agent to stop: %q", got)
	}
}
