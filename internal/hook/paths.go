package hook

import (
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
)

// rel resolves symlinks and counts another worktree of the same repo as
// inside, relative to its own root; ok is false outside the repo.
func (r *Repo) rel(p string) (string, bool) {
	if p == "" || !filepath.IsAbs(p) {
		return "", false
	}
	p = resolve(filepath.Clean(p))
	if rel, ok := under(r.Root(), p); ok {
		return rel, true
	}
	d, err := gitx.FindDirs(existingDir(p))
	if err != nil || d.Common != r.dirs.Common {
		return "", false
	}
	return under(d.Root, p)
}

func under(root, p string) (string, bool) {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func existingDir(p string) string {
	for {
		if fsx.IsDir(p) {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}

// resolve works for paths that don't exist yet.
func resolve(p string) string {
	var rest []string
	for cur := p; ; cur = filepath.Dir(cur) {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(append([]string{real}, rest...)...)
		}
		if filepath.Dir(cur) == cur {
			return p
		}
		rest = append([]string{filepath.Base(cur)}, rest...)
	}
}

// toolFile is the file (for Grep and Glob, the folder) a non-Bash tool works
// on; ok is false when there is none or it lies outside the repo.
func (c *call) toolFile() (abs, rel string, ok bool) {
	p := c.in.Path
	if p == "" {
		return "", "", false
	}
	if !filepath.IsAbs(p) { // the docs say absolute; be safe
		p = filepath.Join(c.in.Cwd, p)
	}
	rel, ok = c.f.rel(p)
	return p, rel, ok
}

// forEachCmd follows cd along cmds; dir is "" once it can't be known ($VAR, ~, cd -, popd).
func forEachCmd(resolve func(string) string, cwd string, cmds []Cmd, fn func(dir string, c Cmd)) {
	dir := resolve(cwd)
	for _, c := range cmds {
		fn(dir, c)
		w := c.Words
		if len(w) == 0 {
			continue
		}
		switch filepath.Base(w[0]) {
		case "cd", "pushd":
			switch {
			case len(w) < 2:
				dir = "" // home: unknown here
			case strings.HasPrefix(w[1], "/"):
				dir = resolve(w[1])
			case dir != "" && !strings.ContainsAny(w[1], "$`~") && w[1] != "-":
				dir = resolve(filepath.Join(dir, w[1]))
			default:
				dir = ""
			}
		case "popd":
			dir = "" // the stack isn't tracked
		}
	}
}
