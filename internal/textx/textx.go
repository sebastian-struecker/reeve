// Package textx holds the small text helpers used across reeve.
package textx

import (
	"fmt"
	"strings"
)

func Plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// FlagNames stops at "--"; "-x", "--x" and "--x=v" all give "x", as Go's flag
// package takes -flag and --flag alike. Values are never part of a name.
func FlagNames(args []string) []string {
	var out []string
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		out = append(out, name)
	}
	return out
}

// Tail returns the last n lines of s, marking a cut.
func Tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return fmt.Sprintf("… (%d lines cut)\n%s", len(lines)-n, strings.Join(lines[len(lines)-n:], "\n"))
}
