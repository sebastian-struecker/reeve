package config

import (
	"fmt"
	"path"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// IsDecision: decisions: names file, from the repo root, or a folder it is in.
func (c *Config) IsDecision(file string) bool {
	for _, p := range c.Decisions {
		if Names(p, file) {
			return true
		}
	}
	return false
}

// validateDecisions refuses an entry that could never match, such as
// `/DECISIONS.md` or `docs/`, as reeve would guard nothing without a word.
func validateDecisions(p string) error {
	switch {
	case p == "" || !doublestar.ValidatePattern(p):
		return fmt.Errorf("%q is not a valid path or glob", p)
	case path.IsAbs(p) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../"):
		return fmt.Errorf("%q: write a plain path from the repo root (`DECISIONS.md`, `docs/adr`)", p)
	}
	return nil
}
