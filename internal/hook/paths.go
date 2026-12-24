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
	p = absIn(c.in.Cwd, p) // the docs say absolute; be safe
	rel, ok = c.f.rel(p)
	return p, rel, ok
}

// forEachCmd follows cd along cmds, back out of each subshell; dir is "" once it can't be known ($VAR, ~, cd -, popd).
func forEachCmd(resolve func(string) string, cwd string, cmds []Cmd, fn func(dir string, c Cmd)) {
	dir := resolve(cwd)
	var outer []string
	for _, c := range cmds {
		for range c.Enter {
			outer = append(outer, dir)
		}
		fn(dir, c)
		dir = dirAfter(resolve, dir, c.Words)
		if n := len(outer) - c.Leave; c.Leave > 0 && n >= 0 {
			dir, outer = outer[n], outer[:n]
		}
	}
}

// dirAfter is the folder after command w ran in dir.
func dirAfter(resolve func(string) string, dir string, w []string) string {
	if len(w) == 0 {
		return dir
	}
	switch filepath.Base(w[0]) {
	case "cd", "pushd":
		switch {
		case len(w) < 2:
			return "" // home: unknown here
		case strings.HasPrefix(w[1], "/"):
			return resolve(w[1])
		case dir != "" && !strings.ContainsAny(w[1], "$`~") && w[1] != "-":
			return resolve(filepath.Join(dir, w[1]))
		}
		return ""
	case "popd":
		return "" // the stack isn't tracked
	}
	return dir
}
