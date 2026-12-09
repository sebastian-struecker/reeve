package config

import (
	"fmt"

	"github.com/bmatcuk/doublestar/v4"
)

// IsTestFile: one of the tests: globs matches path, from the repo root.
func (c *Config) IsTestFile(path string) bool { return MatchesAny(c.Tests, path) }

// MatchesAny: one of the doublestar patterns matches path.
func MatchesAny(patterns []string, path string) bool {
	for _, p := range patterns {
		if ok, _ := doublestar.Match(p, path); ok {
			return true
		}
	}
	return false
}

// sourceFiles are ordinary files of different kinds that no test glob
// should match.
var sourceFiles = []string{"README.md", "main.go", "src/app.ts", "pkg/util/strings.py", "lib/user.rb", "app/src/main/java/App.java"}

// ValidateTestPattern refuses a pattern that doesn't parse, and one that
// matches files of more than one kind (`**`, `*/**`, `**/*.*`), which
// would make nearly every deletion ask.
func ValidateTestPattern(p string) error {
	if p == "" || !doublestar.ValidatePattern(p) {
		return fmt.Errorf("%q is not a valid glob", p)
	}
	n := 0
	for _, f := range sourceFiles {
		if ok, _ := doublestar.Match(p, f); ok {
			n++
		}
	}
	if n > 1 {
		return fmt.Errorf("%q matches nearly every file: name the test files (`**/*_test.go`)", p)
	}
	return nil
}
