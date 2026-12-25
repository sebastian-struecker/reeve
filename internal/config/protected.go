package config

import (
	"fmt"
	"path"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// IsProtected: protected: names file, from the repo root, or a folder it is in.
func (c *Config) IsProtected(file string) bool {
	for _, p := range c.Protected {
		if Covers(p, file) {
			return true
		}
	}
	return false
}

// validateProtected refuses an entry that could never match, such as
// `/DECISIONS.md` or `docs/`, as it would protect nothing without a word.
func validateProtected(p string) error {
	switch {
	case p == "" || !doublestar.ValidatePattern(p):
		return fmt.Errorf("%q is not a valid path or glob", p)
	case path.IsAbs(p) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../"):
		return fmt.Errorf("%q: write a plain path from the repo root (`DECISIONS.md`, `docs/adr`)", p)
	}
	return nil
}
