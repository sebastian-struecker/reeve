package hook

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Integration: PreToolUse and SessionStart through Run on a real repo: main's
// files through their cache and main's test files from git.
func TestPreToolUseInARepo(t *testing.T) {
	testenv.Integration(t)
	repo := newRepo(t, map[string]string{
		".reeve/config.yaml": goodConfig,
		"a_test.go":          "package a\n",
	})
	claude := func(c *event.Call) *event.Call {
		c.Provider = "claude"
		return c
	}
	if o := run(PreToolUse, claude(filePayload(t, repo, "Read", filepath.Join(repo, "api", "h.go")))); o != nil {
		t.Fatalf("a read: %+v", o)
	}
	if o := run(PreToolUse, claude(bashPayload(t, repo, "rm a_test.go"))); !denied(o) {
		t.Fatalf("test file: %+v", o)
	}
	if o := run(SessionStart, claude(payload(t, SessionStart, repo, nil))); !strings.HasPrefix(context(o), "## reeve rules") {
		t.Fatalf("session start: %+v", o)
	}
}
