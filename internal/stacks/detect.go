package stacks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/fsx"
)

// repo is what a stack's conditions look at: a location and the file the
// stack recognised there.
type repo struct {
	root     string // the location
	repoRoot string // where a file not found at the location is looked for
	up       string // "../" per level, "" at the root
	content  string
	scripts  map[string]string // reads: package-json
	targets  map[string]bool   // reads: makefile
	here     bool              // look at the location only
}

// detect returns s's commands at dir by slot; nil when it isn't this stack.
func (s *Stack) detect(repoRoot, dir string) map[string]string {
	r, _, ok := s.open(repoRoot, dir)
	if !ok {
		return nil
	}
	return r.commands(s.slots(), r.vars(s.Vars))
}

// setup gives s's setup command at dir. atRoot: only a file at the repo
// root made it hold, and the root is a workspace, so the member installs
// there; a member of no workspace gets a line of its own instead.
func (s *Stack) setup(repoRoot, dir string) (cmd string, atRoot, ok bool) {
	r, _, ok := s.open(repoRoot, dir)
	if !ok {
		return "", false, false
	}
	o, fromRoot, ok := r.choose(s.Setup)
	if ok && fromRoot && !s.isWorkspace(repoRoot) {
		o, ok = r.chooseHere(s.Setup)
		fromRoot = false
	}
	if !ok {
		return "", false, false
	}
	return expand(o.Cmd, r.vars(s.Vars)), fromRoot, true
}

// isWorkspace: one of s's workspace options holds at the repo root. Its
// file conditions hold there even when s isn't recognised at the root.
func (s *Stack) isWorkspace(repoRoot string) bool {
	r, _, ok := s.open(repoRoot, "")
	if !ok {
		r = repo{root: repoRoot, repoRoot: repoRoot}
	}
	return slices.ContainsFunc(s.Workspace, func(o Option) bool {
		ok, _ := r.holds(o)
		return ok
	})
}

// open reads the first detect file at dir; false when there is none.
func (s *Stack) open(repoRoot, dir string) (repo, string, bool) {
	root := filepath.Join(repoRoot, filepath.FromSlash(dir))
	i := slices.IndexFunc(s.Detect, func(f string) bool { return fsx.IsFile(filepath.Join(root, f)) })
	if i < 0 {
		return repo{}, "", false
	}
	from := s.Detect[i]
	data, err := os.ReadFile(filepath.Join(root, from))
	if err != nil {
		return repo{}, "", false
	}
	r := repo{root: root, repoRoot: repoRoot, content: string(data)}
	if dir != "" {
		r.up = strings.Repeat("../", strings.Count(dir, "/")+1)
	}
	switch s.Reads {
	case "package-json":
		var ok bool
		if r.scripts, ok = packageScripts(data); !ok {
			return repo{}, "", false
		}
	case "makefile":
		r.targets = makeTargets(r.content)
	case "gradle-project":
		r.content = gradleProject(repoRoot, dir, r.content)
	}
	return r, from, true
}

// vars gives each var its first option that holds, "" when none does.
func (r *repo) vars(vs map[string]Options) map[string]string {
	vars := map[string]string{}
	for name, opts := range vs {
		vars[name] = ""
		if o, fromRoot, ok := r.choose(opts); ok {
			vars[name] = r.relative(*o.Value, fromRoot)
		}
	}
	return vars
}

// commands takes each slot's first option that holds; the analyzers take
// every one.
func (r *repo) commands(slots []slot, vars map[string]string) map[string]string {
	cmds := map[string]string{}
	for _, sl := range slots {
		var all []string
		for _, o := range sl.opts {
			if ok, _ := r.holds(o); !ok {
				continue
			}
			all = append(all, expand(o.Cmd, vars))
			if sl.name != Analyze {
				break
			}
		}
		cmds[sl.name] = joinCmds(all...)
	}
	return cmds
}

// choose also reports whether the option held by a file at the repo root.
// File options are tried at the location alone first, so a member's own
// lockfile wins over the root's.
func (r *repo) choose(opts Options) (Option, bool, bool) {
	if r.repoRoot != r.root {
		here := *r
		here.here = true
		for _, o := range opts {
			if len(o.File)+len(o.Dir)+len(o.AnyFile) == 0 {
				continue
			}
			if ok, _ := here.holds(o); ok {
				return o, false, true
			}
		}
	}
	for _, o := range opts {
		if ok, fromRoot := r.holds(o); ok {
			return o, fromRoot, true
		}
	}
	return Option{}, false, false
}

// chooseHere is the first option that holds at the location alone.
func (r *repo) chooseHere(opts Options) (Option, bool) {
	here := *r
	here.here = true
	for _, o := range opts {
		if ok, _ := here.holds(o); ok {
			return o, true
		}
	}
	return Option{}, false
}

// relative rewrites "./gradlew" found at the repo root to "../gradlew".
func (r *repo) relative(v string, fromRoot bool) string {
	if fromRoot && strings.HasPrefix(v, "./") {
		return r.up + v[2:]
	}
	return v
}

func expand(text string, vals map[string]string) string {
	return placeholder.ReplaceAllStringFunc(text, func(m string) string {
		return vals[m[1:len(m)-1]]
	})
}

// find falls back to the repo root unless r.here.
func (r *repo) find(p string, is func(string) bool) (ok, atRoot bool) {
	if is(filepath.Join(r.root, p)) {
		return true, false
	}
	if !r.here && r.repoRoot != r.root && is(filepath.Join(r.repoRoot, p)) {
		return true, true
	}
	return false, false
}

// holds also returns whether a file or dir was found only at the repo root.
func (r *repo) holds(o Option) (ok bool, fromRoot bool) {
	at := func(is func(string) bool) func(string) bool {
		return func(p string) bool {
			ok, atRoot := r.find(p, is)
			fromRoot = fromRoot || atRoot
			return ok
		}
	}
	file, dir := at(fsx.IsFile), at(fsx.IsDir)
	if !every(o.File, file) || !every(o.Dir, dir) ||
		(len(o.AnyFile) > 0 && !slices.ContainsFunc(o.AnyFile, file)) ||
		!strings.Contains(r.content, o.Contains) ||
		(o.re != nil && !o.re.MatchString(r.content)) ||
		(o.Script != "" && !runsOnce(r.scripts[o.Script])) ||
		!every(o.Target, func(t string) bool { return r.targets[t] }) {
		return false, false
	}
	return true, fromRoot
}

func every(xs []string, ok func(string) bool) bool {
	for _, x := range xs {
		if !ok(x) {
			return false
		}
	}
	return true
}
