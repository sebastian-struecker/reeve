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

func rebuiltFolders() []string {
	var out []string
	for _, s := range All() {
		out = append(out, s.Rebuilt...)
	}
	return out
}

// IsRebuilt: p, as git status lists it ("node_modules/" for a folder), is
// in or is a folder a stack names as rebuilt, at any depth.
func IsRebuilt(p string) bool {
	folders := strings.Split(p, "/")
	folders = folders[:len(folders)-1] // the last is a file, or "" after a folder's /
	return slices.ContainsFunc(folders, func(f string) bool { return slices.Contains(rebuiltFolders(), f) })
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
