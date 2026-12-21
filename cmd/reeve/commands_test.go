package main

import (
	"maps"
	"slices"
	"testing"
)

// surface is every command; help, version and the test-only commands stay
// out of the table.
var surface = []string{"init", "start", "status", "setup", "test", "lint", "audit", "check", "done",
	"answer", "approve", "pending", "approval", "report", "clean", "remove", "hook", "rules", "commands"}

// The dispatch table has exactly the surface's commands.
func TestCommands(t *testing.T) {
	t.Parallel()
	if got, want := slices.Sorted(maps.Keys(commands)), slices.Sorted(slices.Values(surface)); !slices.Equal(got, want) {
		t.Fatalf("commands %v, want %v", got, want)
	}
}
