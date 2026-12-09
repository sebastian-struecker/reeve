package stacks

import (
	"path"

	"github.com/sebastian-struecker/reeve/internal/gitx"
)

type Recognition struct {
	Key   string // "go" at the root, "node@web" in a subfolder
	Stack *Stack
	Dir   string // the location, a slash path; "" for the root
	File  string // the detect file, relative to the repo root

	root string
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

func recogniseAt(root, dir string) []Recognition {
	var out []Recognition
	for i := range All() {
		s := &All()[i]
		_, from, ok := s.open(root, dir)
		if !ok {
			continue
		}
		r := Recognition{Key: s.ID, Stack: s, Dir: dir, File: path.Join(dir, from), root: root}
		if dir != "" {
			r.Key = s.ID + "@" + dir
		}
		out = append(out, r)
	}
	return out
}

func foldLint(cmds map[string]string) map[string]string {
	out := map[string]string{}
	for sl, c := range cmds {
		switch {
		case sl == Analyze:
		case sl == "lint":
			c = joinCmds(c, cmds[Analyze])
			fallthrough
		default:
			if c != "" {
				out[sl] = c
			}
		}
	}
	return out
}
