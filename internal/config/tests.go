package config

import (
	"fmt"
	"path"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// IsTestFile: one of the tests: globs matches path, from the repo root.
func (c *Config) IsTestFile(path string) bool { return MatchesAny(c.Tests, path) }

// Covers reports whether target, a path or doublestar glob from the repo
// root, is file or one of its folders; "." covers every file.
func Covers(target, file string) bool {
	for f := file; f != "." && f != "/"; f = path.Dir(f) {
		if ok, _ := doublestar.Match(target, f); ok {
			return true
		}
	}
	return target == "."
}

// Names reports whether target is file or one of its folders, as a plain
// path, which may hold brackets (app/[id]), or as a glob. Both readings
// count, so app/[id] also names app/i/….
func Names(target, file string) bool {
	return file == target || strings.HasPrefix(file, target+"/") || Covers(target, file)
}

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
