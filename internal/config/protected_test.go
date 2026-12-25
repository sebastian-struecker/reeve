package config

import (
	"strings"
	"testing"
)

func TestIsProtected(t *testing.T) {
	t.Parallel()
	c := &Config{Protected: []string{"DECISIONS.md", "docs/adr", "**/RULES.md", "app/[id]"}}
	for file, want := range map[string]bool{
		"DECISIONS.md":          true,
		"api/DECISIONS.md":      false,
		"docs/adr/0001-x.md":    true,
		"docs/adr/old/0.md":     true,
		"docs/adrift.md":        false,
		"RULES.md":              true,
		"services/api/RULES.md": true,
		"main.go":               false,
		"app/[id]/page.md":      true,
		"app/i/page.md":         true,
	} {
		if got := c.IsProtected(file); got != want {
			t.Errorf("%s: %v", file, got)
		}
	}
	if (&Config{}).IsProtected("DECISIONS.md") {
		t.Error("no protected: key: nothing is protected")
	}
}

// An entry that could never match would protect nothing without a word.
func TestValidateProtected(t *testing.T) {
	t.Parallel()
	for p, bad := range map[string]string{
		"DECISIONS.md": "", "docs/adr": "", "docs/**/*.md": "", ".reeve": "",
		"": "not a valid path", "docs/[a": "not a valid path",
		"/DECISIONS.md": "plain path", "./DECISIONS.md": "plain path", "docs/": "plain path", "../x.md": "plain path",
	} {
		_, err := ParseConfig(ConfigPath, []byte(VersionLine()+"protected: ['"+p+"']\n"))
		switch {
		case bad == "" && err != nil:
			t.Errorf("%q: %v", p, err)
		case bad != "" && (err == nil || !strings.Contains(err.Error(), "protected: ") || !strings.Contains(err.Error(), bad)):
			t.Errorf("%q: %v, want %q", p, err, bad)
		}
	}
}
