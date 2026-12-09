package stacks

import (
	"regexp"
	"strings"
)

// makeTarget's ":" doesn't start an assignment (":=", "::="). makeVar
// matches a target-specific variable (`test: GOFLAGS=-x`), which declares
// no rule.
var (
	makeTarget = regexp.MustCompile(`^([A-Za-z0-9_.-]+(?:[ \t]+[A-Za-z0-9_.-]+)*)[ \t]*::?((?:[^=:].*)?)$`)
	makeVar    = regexp.MustCompile(`^\s*(?:override\s+|export\s+)?[A-Za-z_][A-Za-z0-9_.-]*\s*(?:::|:|\+|\?|!)?=`)
)

// makeTargets skips define … endef bodies, export lines and target-specific
// variables.
func makeTargets(data string) map[string]bool {
	has := map[string]bool{}
	inDefine := false
	for _, line := range strings.Split(data, "\n") {
		first := strings.Fields(line)
		switch {
		case inDefine:
			inDefine = !(len(first) > 0 && first[0] == "endef")
			continue
		case len(first) > 0 && first[0] == "define" && !strings.HasPrefix(line, "\t"):
			inDefine = true
			continue
		case len(first) > 0 && first[0] == "export":
			continue
		}
		m := makeTarget.FindStringSubmatch(line)
		if m == nil || makeVar.MatchString(m[2]) {
			continue
		}
		for _, t := range strings.Fields(m[1]) {
			has[t] = true
		}
	}
	return has
}
