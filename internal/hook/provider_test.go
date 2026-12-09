package hook

import (
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/providertest"
)

func init() { providertest.Register() }

func fakeCall(c *event.Call) *event.Call {
	c.Provider = providertest.ID
	return c
}

func TestBlockBecomesAReportWithoutBlocksBefore(t *testing.T) {
	t.Parallel()
	o := newFacts(t, goodConfig).pre(fakeCall(bashPayload(t, root, "git push")))
	if o == nil || o.Deny != "" || !strings.Contains(o.Context, "reeve would have blocked this call, but Fake Tool runs it anyway") || !strings.Contains(o.Context, "`git push` is blocked") {
		t.Fatalf("got %+v", o)
	}
	// Claude Code blocks it.
	if o := newFacts(t, goodConfig).pre(bashPayload(t, root, "git push")); !denied(o) {
		t.Fatalf("claude: %+v", o)
	}
}

func TestFitProvider(t *testing.T) {
	t.Parallel()
	block := &event.Result{Deny: "no", Message: "warn"}
	fake := &call{in: fakeCall(&event.Call{})}
	if got := fake.fitProvider(PreToolUse, block); got.Deny != "" || got.Message != "warn" || !strings.HasPrefix(got.Context, "reeve would have blocked") || !strings.HasSuffix(got.Context, "\n\nno") {
		t.Errorf("fake PreToolUse: %+v", got)
	}
	if got := fake.fitProvider(PostToolUse, block); got != block {
		t.Errorf("another event is left alone: %+v", got)
	}
	if got := (&call{in: &event.Call{}}).fitProvider(PreToolUse, block); got != block {
		t.Errorf("a provider that blocks before: %+v", got)
	}
	if got := fake.fitProvider(PreToolUse, nil); got != nil {
		t.Errorf("no answer: %+v", got)
	}
}
