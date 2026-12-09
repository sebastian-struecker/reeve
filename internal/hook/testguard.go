package hook

import (
	"path"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// The test guard: a test file main has may not be deleted, or renamed to a
// path that isn't a test file, without the human. Adding and editing tests
// is free; reeve done asks the human about what gets past the guard. Test
// files are what main's tests: globs match; with approvals: off on main, or
// no tests: (also when main's config doesn't load), the guard is off.

func reasonTestDelete(rel, branch string) string {
	approve := "reeve approve --test-delete " + rel
	if branch != "" {
		approve += " " + branch
	}
	return "reeve: `" + rel + "` is a test file on main. Deleting it, or renaming it to a path that isn't a test, needs the human: say why it should go and stop; they can approve it with `" + approve + "`, and then you may. Adding and editing tests is fine."
}

func testGuard(c *call, cmds []Cmd) (string, error) {
	s := c.f.settings()
	if c.in.Kind != event.Shell || !s.Approvals.Asks() || len(s.Tests) == 0 {
		return "", nil
	}
	gones := deleteTargets(c.f, c.in.Cwd, cmds)
	isTest := s.IsTestFile
	gones = slices.DeleteFunc(gones, func(g gone) bool { return !mayHoldTest(c.f, g.from, isTest) })
	if len(gones) == 0 {
		return "", nil // nothing that could be a test file: no git call
	}
	files, err := c.f.mainTestFiles()
	if err != nil {
		return "", err
	}
	for _, f := range files {
		for _, g := range gones {
			if !hits(g.from, f) || isTest(movedTo(g, f)) {
				continue
			}
			if ok, err := c.f.testDeleteApproved(f); err != nil || !ok {
				return reasonTestDelete(f, c.f.branch()), err
			}
		}
	}
	return "", nil
}

// testDeleteApproved reads the branch's approvals and main's copy of file
// only for a deletion the guard would block.
func (r *Repo) branch() string {
	b, _ := gitx.CurrentBranch(r.root())
	return b
}

func (r *Repo) testDeleteApproved(file string) (bool, error) {
	branch := r.branch()
	if branch == "" {
		return false, nil
	}
	w, err := state.Open(r.root())
	if err != nil {
		return false, err
	}
	approved, err := w.LoadApprovals(branch)
	if err != nil || len(approved) == 0 {
		return false, err
	}
	objs, err := gitx.Objects(r.root(), gitx.BranchRef(gitx.DefaultBranch)+":"+file)
	if err != nil || len(objs) != 1 {
		return false, err
	}
	return state.Approved(approved, state.TestDeleteKey(file, objs[0].Data)), nil
}

// mayHoldTest: a plain path that isn't a test file and isn't a folder holds
// none; a glob or a folder might.
func mayHoldTest(f facts, target string, isTest func(string) bool) bool {
	return hasMeta(target) || isTest(target) || f.isDir(path.Join(f.root(), target))
}

// movedTo is where file lands when g moves it; "" when g deletes it. A
// glob's match keeps its own name only when it goes into a folder.
func movedTo(g gone, file string) string {
	switch {
	case g.to == "":
		return ""
	case hasMeta(g.from) && !g.into:
		return g.to
	case hasMeta(g.from):
		return path.Join(g.to, path.Base(file))
	case g.into:
		return path.Join(g.to, path.Base(g.from), strings.TrimPrefix(strings.TrimPrefix(file, g.from), "/"))
	case file == g.from:
		return g.to
	}
	return path.Join(g.to, strings.TrimPrefix(file, g.from+"/"))
}

// mainTestFiles is cached per commit of main and per tests: globs, so a
// delete near a test file spawns no process either.
func (r *Repo) mainTestFiles() ([]string, error) {
	m := r.main()
	key := mainCacheKey + "\x00" + strings.Join(r.Settings.Tests, "\x00")
	return state.FromMain(m, "main-tests.json", key, func() ([]string, bool, error) {
		files, err := gitx.ListFiles(m.Dir, m.Ref())
		return slices.DeleteFunc(files, func(f string) bool { return !r.Settings.IsTestFile(f) }), true, err
	})
}

// hits reports whether target, a path or shell glob, is file or one of its directories.
func hits(target, file string) bool {
	for f := file; f != "." && f != "/"; f = path.Dir(f) {
		if ok, _ := doublestar.Match(target, f); ok {
			return true
		}
	}
	return target == "."
}

func hasMeta(s string) bool { return strings.ContainsAny(s, "*?[{") }

func quoteMeta(s string) string {
	if !hasMeta(s) && !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for _, c := range s {
		if strings.ContainsRune(`*?[]{}\`, c) {
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}
	return b.String()
}
