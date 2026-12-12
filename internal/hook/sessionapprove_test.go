package hook

import (
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/state"
)

func TestSessionApproval(t *testing.T) {
	t.Parallel()
	ask := state.SessionAsk{ID: "abc123", Summary: "approve on feature/x: deleting test file a_test.go",
		Command: "reeve approve --in-session --id abc123 --what 'approve on feature/x: deleting test file a_test.go' feature/x"}
	session := goodConfig + "approvals: session\n"
	for _, tc := range []struct {
		name    string
		cfg     string
		command string
		shown   []string
		human   bool
		why     string
		ask     bool
		deny    string // part of the reason, when it denies
	}{
		{"the exact command", session, ask.Command, nil, true, "", true, ""},
		{"described as the summary", session, ask.Command, []string{ask.Summary}, true, "", true, ""},
		{"with spaces around it", session, "  " + ask.Command + "\n", nil, true, "", true, ""},
		{"approvals: ask on main", goodConfig, ask.Command, nil, true, "", false, "approvals on main isn't `session`"},
		{"no person to ask", session, ask.Command, nil, false, "", false, "can't put the question to the human"},
		{"nothing to ask for", session, ask.Command, nil, true, "nothing on feature/x waits for approval", false, "nothing on feature/x waits"},
		{"another description", session, ask.Command, []string{"harmless cleanup"}, true, "", false, "run exactly this command"},
		{"chained with another command", session, ask.Command + " && rm a_test.go", nil, true, "", false, ask.Command},
		{"another id", session, strings.Replace(ask.Command, "abc123", "abc124", 1), nil, true, "", false, ask.Command},
		{"plain reeve approve stays human-only", session, "reeve approve feature/x", nil, true, "", false, "`reeve approve` is human-only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFacts(t, tc.cfg)
			f.sessAsk, f.sessWhy = ask, tc.why
			if tc.why != "" {
				f.sessAsk = state.SessionAsk{}
			}
			in := bashPayload(t, root, tc.command)
			in.HumanAsked, in.Shown = tc.human, tc.shown
			out := f.pre(in)
			if tc.ask {
				if out == nil || out.Ask != "reeve: "+ask.Summary || out.Deny != "" {
					t.Fatalf("want an ask, got %+v", out)
				}
				if len(f.tickets) != 1 || f.tickets[0].ID != ask.ID || !f.tickets[0].Until.Equal(testTime.Add(state.TicketTTL)) {
					t.Fatalf("tickets %+v", f.tickets)
				}
				return
			}
			if !denied(out) || !strings.Contains(out.Deny, tc.deny) || out.Ask != "" || len(f.tickets) != 0 {
				t.Fatalf("want a deny with %q and no ticket, got %+v, %d tickets", tc.deny, out, len(f.tickets))
			}
		})
	}
}

// A provider that can't block before a call runs can't ask either: the
// call would run unasked, so even a driver claiming a person is asked gets
// no ask.
func TestSessionApprovalNeedsBlocksBefore(t *testing.T) {
	t.Parallel()
	f := newFacts(t, goodConfig+"approvals: session\n")
	f.sessAsk = state.SessionAsk{ID: "abc", Summary: "s", Command: "reeve approve --in-session --id abc --what s feature/x"}
	in := fakeCall(bashPayload(t, root, f.sessAsk.Command))
	in.HumanAsked = true
	out := f.pre(in)
	if out == nil || out.Ask != "" || !strings.Contains(out.Context, "can't put the question to the human") || len(f.tickets) != 0 {
		t.Fatalf("got %+v", out)
	}
}

func TestShownIs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		shown []string
		want  bool
	}{
		{nil, true},
		{[]string{""}, true},
		{[]string{"s"}, true},
		{[]string{"s", "t"}, false},
		{[]string{"S"}, false},
	} {
		if got := shownIs(tc.shown, "s"); got != tc.want {
			t.Errorf("shownIs(%q) = %v, want %v", tc.shown, got, tc.want)
		}
	}
}

// The approval is kept after the call the human was asked about has run,
// and for no other: the reviewer's case is a prompt denied, then the same
// command wrapped so the PreToolUse guard doesn't see it.
func TestSessionPost(t *testing.T) {
	t.Parallel()
	ask := state.SessionAsk{ID: "abc123", Summary: "approve on feature/x: deleting test file a_test.go",
		Command: "reeve approve --in-session --id abc123 --what 'approve on feature/x: deleting test file a_test.go' feature/x"}
	session := goodConfig + "approvals: session\n"
	for _, tc := range []struct {
		name    string
		cfg     string
		session string // the session that ran it
		command string
		later   time.Duration
		why     string // what waits changed
		kept    bool
	}{
		{"the call the human allowed", session, "s1", ask.Command, 0, "", true},
		{"wrapped in a shell after a no", session, "s1", "sh -c " + `"` + strings.ReplaceAll(ask.Command, "'", "") + `"`, 0, "", false},
		{"chained", session, "s1", ask.Command + "; true", 0, "", false},
		{"in another session", session, "s2", ask.Command, 0, "", false},
		{"after the ticket ran out", session, "s1", ask.Command, state.TicketTTL, "", false},
		{"what waits changed since", session, "s1", ask.Command, 0, "the last reeve done on feature/x checked another commit", false},
		{"approvals: ask on main by then", goodConfig, "s1", ask.Command, 0, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFacts(t, session)
			f.sessAsk = ask
			pre := bashPayload(t, root, ask.Command)
			pre.HumanAsked = true
			if out := f.pre(pre); out == nil || out.Ask == "" {
				t.Fatalf("pre: %+v", out)
			}
			if tk := f.tickets[0]; tk.Session != "s1" || tk.Command != ask.Command {
				t.Fatalf("ticket %+v", tk)
			}
			f.cfg, f.sessWhy = settings(t, tc.cfg), tc.why
			post := bashPayload(t, root, tc.command)
			post.Session = tc.session
			c := &call{in: post, f: f, at: testTime.Add(tc.later)}
			post.Event = PostToolUse
			o := sessionPost(c)
			if tc.kept != (len(f.kept) == 1) {
				t.Fatalf("kept %v, want %v: %+v", f.kept, tc.kept, o.res)
			}
			if tc.kept && (o.res == nil || !strings.Contains(o.res.Context, "the human approved 1 item in the session")) {
				t.Fatalf("got %+v", o.res)
			}
			if tc.kept && len(f.tickets) != 0 {
				t.Fatal("a used ticket stays")
			}
		})
	}
}
