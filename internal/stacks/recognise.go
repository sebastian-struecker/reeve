package stacks

import (
	"path"
	"path/filepath"
	"slices"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
)

type Recognition struct {
	Key   string // "go" at the root, "node@web" in a subfolder
	Stack *Stack
	Dir   string // the location, a slash path; "" for the root
	File  string // the detect file, relative to the repo root
}

// Recognise lists the root first, then each subfolder by name, each
// location's stacks by order.
func Recognise(root string) []Recognition {
	return recognise(root, gitx.Ignored)
}

// ignoredFunc is gitx.Ignored: which of paths git ignores in root.
type ignoredFunc func(root string, paths []string) (map[string]bool, error)

func recognise(root string, ignored ignoredFunc) []Recognition {
	out := recogniseAt(root, "")
	for _, dir := range locations(root, ignored) {
		out = append(out, recogniseAt(root, dir)...)
	}
	return out
}

// recogniseAt: a stack is at dir when one of its detect files is, the
// first that is being the one recognised.
func recogniseAt(root, dir string) []Recognition {
	var out []Recognition
	for i := range All() {
		s := &All()[i]
		j := slices.IndexFunc(s.Detect, func(f string) bool {
			return fsx.IsFile(filepath.Join(root, filepath.FromSlash(dir), f))
		})
		if j < 0 {
			continue
		}
		r := Recognition{Key: s.ID, Stack: s, Dir: dir, File: path.Join(dir, s.Detect[j])}
		if dir != "" {
			r.Key = s.ID + "@" + dir
		}
		out = append(out, r)
	}
	return out
}

// TestGlobs are recs' test file globs, each once, in recs' order.
func TestGlobs(recs []Recognition) []string {
	var out []string
	for _, r := range recs {
		for _, p := range r.Stack.Tests {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}
