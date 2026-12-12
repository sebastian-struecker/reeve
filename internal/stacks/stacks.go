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

// IsRebuilt: p is a folder a stack names as rebuilt, at any depth, as git
// status --ignored=matching lists one that is ignored as a whole
// ("web/node_modules/"). A file inside one ("dist/.env") doesn't count: git
// lists it alone when the folder also holds tracked files.
func IsRebuilt(p string) bool {
	folder, ok := strings.CutSuffix(p, "/")
	return ok && slices.Contains(rebuiltFolders(), path.Base(folder))
}
