package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// REEVE_REVIEWER=1 silences the hook before it reads a payload. Without it, the
// unreadable payload (go test's stdin is empty) in a reeve repo is denied.
// Boundary: a real reeve repo for the hook to open.
func TestHookLeavesReviewersAlone(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, map[string]string{".reeve/config.yaml": config.VersionLine() + "providers: [claude]\n"})
	var out, errb bytes.Buffer
	if code := runHook(human, repo, []string{"--provider", "claude", "PreToolUse"}, &out, &errb); code != exitOK || !strings.Contains(out.String(), "couldn't read this tool call") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), errb.String())
	}
	t.Setenv("REEVE_REVIEWER", "1")
	out.Reset()
	if code := runHook(human, repo, []string{"--provider", "claude", "PreToolUse"}, &out, &errb); code != exitOK || out.Len() != 0 {
		t.Fatalf("reviewer: exit %d, stdout %q", code, out.String())
	}
}
