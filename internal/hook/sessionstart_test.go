package hook

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/providertest"
)

func claudeRules() string {
	p, _ := provider.Get("claude")
	return Rules(p, nil)
}

func mustProvider(t *testing.T, id string) *provider.Provider {
	t.Helper()
	p, ok := provider.Get(id)
	if !ok {
		t.Fatalf("no provider %s", id)
	}
	return p
}

// The session start answer is the rules, in the provider's words, within
// Claude Code's 10,000-character cap on context.
func TestSessionStartGivesTheRules(t *testing.T) {
	t.Parallel()
	c := &call{in: &event.Call{Provider: "claude"}, f: &memFacts{cfg: &config.Settings{}}}
	out := sessionStart(c, nil)
	if out.res == nil || out.res.Context != claudeRules() {
		t.Fatalf("got %+v", out.res)
	}
	if n := len(out.res.Context); n > 10000 {
		t.Fatalf("context is %d characters, over Claude Code's 10,000 cap", n)
	}
}

func TestRulesSayHowToFinish(t *testing.T) {
	t.Parallel()
	rules := claudeRules()
	for _, want := range []string{"`reeve start <slug> --type", "never in the main checkout", "`reeve done`", "`reeve answer <id> fixed`", "10-minute timeout", "`timeout: 600000`", "exits with code 3", "report what it printed, including the `reeve approve` command, and stop", "`reeve approve --in-session` command, run exactly that instead of stopping", "still needs the same approval, report it and stop", "Never run `reeve approve` any other way", "`git push`", "`--no-verify`", "a test file that exists on main", "unless main sets `approvals: off`", "unless the branch also drops or changes one of main's lines there"} {
		if !strings.Contains(rules, want) {
			t.Errorf("rules lack %q", want)
		}
	}
	// Without a provider, the rules name no tool.
	placeholder := regexp.MustCompile(`\{[a-z_]+\}`)
	neutral := Rules(nil, nil)
	if placeholder.MatchString(neutral) || strings.Contains(neutral, "Bash") || !strings.Contains(neutral, "up to 10 minutes") ||
		strings.Contains(neutral, "Blocked by the hooks") {
		t.Errorf("neutral rules:\n%s", neutral)
	}
	if r := claudeRules(); placeholder.MatchString(r) || !strings.Contains(r, "Blocked by the hooks:") {
		t.Errorf("claude rules:\n%s", r)
	}
	fake := mustProvider(t, providertest.ID)
	if r := Rules(fake, nil); placeholder.MatchString(r) || fake.LongCommand == "" || !strings.Contains(r, fake.LongCommand) || strings.Contains(r, "timeout: 600000") {
		t.Errorf("the fake tool's rules use its own words for a long command:\n%s", r)
	}
}

func TestLeaveRule(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, how, want string
	}{
		{"a tool that can't leave: no rule", "", ""},
		{"a tool that can: how, as a rule line", "with the X tool",
			"- Before this session moves on from a worktree, to start another session or to run `reeve clean` from the main checkout, leave it with the X tool.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := leaveRule(tt.how); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRulesSayHowToLeaveAWorktree(t *testing.T) {
	t.Parallel()
	if r := claudeRules(); !strings.Contains(r, "Report what it kept, and why.\n- Before this session moves on from a worktree") || !strings.Contains(r, "ExitWorktree tool (`action: keep`)") {
		t.Errorf("claude rules:\n%s", r)
	}
	if r := Rules(nil, nil); strings.Contains(r, "moves on from a worktree") || !strings.Contains(r, "Report what it kept, and why.\n- Work ends") {
		t.Errorf("neutral rules:\n%s", r)
	}
}

// A new command is added here and to the rules.
func TestRulesNameOnlyExistingCommands(t *testing.T) {
	t.Parallel()
	known := map[string]bool{"start": true, "status": true, "done": true, "remove": true,
		"test": true, "lint": true, "audit": true, "setup": true,
		"answer": true, "approve": true, "report": true, "stacks": true, "clean": true}
	for _, m := range regexp.MustCompile("`reeve ([a-z]+)").FindAllStringSubmatch(rulesText, -1) {
		if !known[m[1]] {
			t.Errorf("rules name `reeve %s`, which doesn't exist yet", m[1])
		}
	}
}

// Only a repo with decisions: gets the rules about them, still within the
// cap on context.
func TestDecisionRules(t *testing.T) {
	t.Parallel()
	if r := claudeRules(); strings.Contains(r, "decision is deep") {
		t.Errorf("no decisions:, yet:\n%s", r)
	}
	settings := &config.Settings{}
	settings.Decisions = []string{"DECISIONS.md", "docs/adr"}
	c := &call{in: &event.Call{Provider: "claude"}, f: &memFacts{cfg: settings}}
	r := sessionStart(c, nil).res.Context
	for _, want := range []string{"`DECISIONS.md`, `docs/adr`", "Read them before you plan", "ask the human and stop until they answer", "Add only what they decided", "\n- Work ends with"} {
		if !strings.Contains(r, want) {
			t.Errorf("lacks %q:\n%s", want, r)
		}
	}
	if len(r) > 10000 {
		t.Errorf("%d characters, over Claude Code's cap", len(r))
	}
}
