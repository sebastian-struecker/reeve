// Package textx holds the small text helpers used across reeve.
package textx

import "strings"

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
