package stacks

import (
	"encoding/json"
	"regexp"
	"strings"
)

// npmNoTest is the test script `npm init` writes.
const npmNoTest = `echo "Error: no test specified" && exit 1`

func packageScripts(data []byte) (scripts map[string]string, ok bool) {
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return nil, false
	}
	return pkg.Scripts, true
}

var watchOrFix = regexp.MustCompile(`(^|\s)(--watch|--watchAll|-w|--fix)(\s|=|$)`)

// runsOnce rejects empty scripts, npm's placeholder, watchers and fixers.
func runsOnce(script string) bool {
	s := strings.TrimSpace(script)
	if s == "" || s == npmNoTest || watchOrFix.MatchString(s) {
		return false
	}
	if f := strings.Fields(s); f[0] == "vitest" && !strings.Contains(s, " run") && !strings.Contains(s, "--run") {
		return false // vitest watches by default on a terminal
	}
	return true
}
