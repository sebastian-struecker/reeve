package state

import (
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
)

// Session state lives in git config: a branch started with reeve start has
// branch.<b>.reeve-type (its task type) and branch.<b>.reeve-base (the main
// commit it started from, so "merged" can tell own work from main's).

func typeKey(branch string) string { return "branch." + branch + ".reeve-type" }
func baseKey(branch string) string { return "branch." + branch + ".reeve-base" }

func GetType(dir, branch string) (string, error) {
	v, _, err := gitx.ConfigGet(dir, typeKey(branch))
	return v, err
}

func SetType(dir, branch, typ string) error {
	return gitx.ConfigSet(dir, typeKey(branch), typ)
}

func GetBase(dir, branch string) (string, error) {
	v, _, err := gitx.ConfigGet(dir, baseKey(branch))
	return v, err
}

func SetBase(dir, branch, commit string) error {
	return gitx.ConfigSet(dir, baseKey(branch), commit)
}

// UnsetType removes reeve-type and reeve-base, and the branch's config section if
// nothing else is left in it. Absent is not an error.
func UnsetType(dir, branch string) error {
	for _, k := range []string{typeKey(branch), baseKey(branch)} {
		if err := gitx.ConfigUnset(dir, k); err != nil {
			return err
		}
	}
	return gitx.RemoveSectionIfEmpty(dir, "branch."+branch)
}

func Types(dir string) (map[string]string, error) {
	return branchKeys(dir, "reeve-type")
}

func ReeveBranches(dir string) ([]string, error) {
	m, err := gitx.ConfigGetRegexp(dir, `^branch\..*\.reeve-(type|base)$`)
	if err != nil {
		return nil, err
	}
	return branchesOf(m), nil
}

// branchesOf names the branches of branch.<name>.<key> config keys, each once.
func branchesOf(keys map[string]string) []string {
	seen := map[string]bool{}
	var out []string
	for name := range keys {
		i := strings.LastIndex(name, ".")
		b := strings.TrimPrefix(name[:i], "branch.")
		if !seen[b] {
			seen[b] = true
			out = append(out, b)
		}
	}
	return out
}

func branchKeys(dir, key string) (map[string]string, error) {
	m, err := gitx.ConfigGetRegexp(dir, `^branch\..*\.`+key+`$`)
	if err != nil {
		return nil, err
	}
	return byBranch(m, key), nil
}

// byBranch keys the values of branch.<name>.<key> config keys by name.
func byBranch(keys map[string]string, key string) map[string]string {
	out := make(map[string]string, len(keys))
	for name, v := range keys {
		out[strings.TrimSuffix(strings.TrimPrefix(name, "branch."), "."+key)] = v
	}
	return out
}
