package stacks

import (
	"slices"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
)

// shippedTestPatterns are every shipped stack's test patterns.
func shippedTestPatterns() []string {
	var out []string
	for _, s := range All() {
		for _, p := range s.Tests {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// The shipped patterns, as reeve init writes them to tests:.
func TestShippedTestPatterns(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]bool{
		"main_test.go":                        true,
		"internal/x/x_test.go":                true,
		"internal/x/x.go":                     false,
		"web/src/app.test.tsx":                true,
		"web/src/app.spec.mjs":                true,
		"web/src/__tests__/snap.js.snap":      true,
		"web/src/app.tsx":                     false,
		"tests/test_api.py":                   true,
		"pkg/api_test.py":                     true,
		"pkg/api.py":                          false,
		"app/src/test/java/AppTest.java":      true,
		"app/src/integrationTest/kotlin/A.kt": true,
		"app/src/main/java/App.java":          false,
		"Tests/AppTests/AppTests.swift":       true,
		"Sources/App/App.swift":               false,
		"tests/cli.rs":                        true,
		"src/lib.rs":                          false,
		"spec/user_spec.rb":                   true,
		"test/user_test.rb":                   true,
		"app/models/user.rb":                  false,
		"tests/Unit/UserTest.php":             true,
		"src/User.php":                        false,
		"Makefile":                            false,
		"docs/testing.md":                     false,
	} {
		if got := config.MatchesAny(shippedTestPatterns(), path); got != want {
			t.Errorf("%s: got %v, want %v", path, got, want)
		}
	}
}

func TestParseRejectsABadTestPattern(t *testing.T) {
	t.Parallel()
	_, err := parse("x", []byte("name: X\norder: 1\ntests: ['**']\n"))
	if err == nil {
		t.Fatal("no error")
	}
}
