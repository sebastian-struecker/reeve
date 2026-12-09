package main

import (
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/provider"
)

func TestApprovalUntil(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	ps := []*provider.Provider{
		{ID: "claude", LongTimeout: 10 * time.Minute},
		{ID: "short", LongTimeout: 2 * time.Minute},
		{ID: "none"},
	}
	for _, tc := range []struct {
		name  string
		tools []string
		want  time.Time
	}{
		{"a human", nil, time.Time{}},
		{"Claude Code", []string{"claude"}, now.Add(7 * time.Minute)},
		{"a timeout too short to wait in", []string{"short"}, time.Time{}},
		{"no long_timeout", []string{"none"}, time.Time{}},
		{"two tools at once", []string{"claude", "short"}, time.Time{}},
	} {
		if got := approvalUntil(now, tc.tools, ps); !got.Equal(tc.want) {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}
