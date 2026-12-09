package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/stacks"
)

// tableColumn returns the first column of the table under "## <section>"
// in file (relative to the repo root), without its header rows.
func tableColumn(t *testing.T, file, section string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../..", file))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(data), "\n## "+section+"\n")
	if !ok {
		t.Fatalf("%s has no section %q", file, section)
	}
	if i := strings.Index(rest, "\n## "); i >= 0 {
		rest = rest[:i]
	}
	var col []string
	rows := 0
	for _, line := range strings.Split(rest, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		if rows++; rows <= 2 {
			continue
		}
		cell := strings.TrimSpace(strings.Split(line, "|")[1])
		col = append(col, strings.Trim(cell, "`"))
	}
	return col
}

func TestDocsListEveryStack(t *testing.T) {
	var want []string
	for _, s := range stacks.All() {
		want = append(want, s.Name)
	}
	if got := tableColumn(t, "docs/stacks.md", "Recognised stacks"); !slices.Equal(got, want) {
		t.Errorf("docs/stacks.md's table lists %q; the stacks in stacks/ are %q, by their order", got, want)
	}
}

// The Providers section's first table lists the providers in their order.
func TestReadmeListsEveryProvider(t *testing.T) {
	var want []string
	for _, p := range provider.All() {
		want = append(want, p.Name)
	}
	if got := tableColumn(t, "README.md", "Providers"); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Errorf("README.md's Providers table lists %q; the providers in providers/ are %q, by their order", got, want)
	}
}
