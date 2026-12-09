package stacks

import (
	"path"
	"slices"
	"strings"
	"sync"

	stackfiles "github.com/sebastian-struecker/reeve/stacks"
)

// All is in order. It loads on first use, not at init: most commands never
// need it.
var All = sync.OnceValue(func() []Stack {
	all, err := Load(stackfiles.FS)
	if err != nil {
		panic(err)
	}
	return all
})

func dependencyFiles() []string {
	var out []string
	for _, s := range All() {
		out = append(out, s.Files...)
	}
	return out
}

// IsDependencyFile: a stack names p's base name as a dependency file.
func IsDependencyFile(p string) bool {
	return slices.Contains(dependencyFiles(), path.Base(p))
}

// Analyze is the slot of a stack's analyzers; Suggest adds them to lint.
const Analyze = "analyze"

// joinCmds drops repeats, since a stack's lint and its analyzers may name
// the same tool. Its inputs are lines reeve builds itself, never a repo's
// scripts, so splitting on " && " never cuts a quoted argument.
func joinCmds(cmds ...string) string {
	var parts []string
	for _, c := range cmds {
		for _, p := range strings.Split(c, " && ") {
			if p != "" && !slices.Contains(parts, p) {
				parts = append(parts, p)
			}
		}
	}
	return strings.Join(parts, " && ")
}
