package hook

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// The test guard: a test file main has may not be deleted, or renamed to a
// path that isn't a test file, without the human. Adding and editing tests
// is free; reeve done asks the human about what gets past the guard. Test
// files are what main's tests: globs match; with approvals: off on main, or
// no tests: (also when main's config doesn't load), the guard is off.

// shownFiles is how many test files a block names; the approve command,
// which reeve approve expands, covers the rest.
const shownFiles = 10

// reasonTestDelete names the test files the call would take away and one
// reeve approve for them all, by the targets the agent's command named.
func reasonTestDelete(open, targets []string, branch string) string {
	approve := testDeleteApprove(targets, branch)
	what, them, they := testDeleteWords(open)
	return "reeve: " + what + ". Deleting " + them + ", or renaming " + them + " to a path that isn't a test, needs the human: say why " + they +
		" should go and stop; they can approve with `" + approve + "` at the top of their checkout, and then you may. " +
		"One approval covers many: --test-delete takes a file, a folder or a quoted glob and repeats, so if more test files are to go, ask for them all at once. " +
		"Adding and editing tests is fine."
}

// testDeleteApprove is the reeve approve that approves deleting targets.
func testDeleteApprove(targets []string, branch string) string {
	approve := "reeve approve"
	for _, t := range targets {
		approve += " --test-delete " + runx.ShellQuote(t)
	}
	if branch != "" {
		approve += " " + runx.ShellQuote(branch)
	}
	return approve
}

// testDeleteWords say what open is, and the pronouns for it.
func testDeleteWords(open []string) (what, them, they string) {
	if len(open) > 1 {
		return fmt.Sprintf("this takes away %d test files main has: %s", len(open), fileList(open)), "them", "they"
	}
	return "`" + open[0] + "` is a test file on main", "it", "it"
}

// fileList names the first shownFiles files and counts the rest.
func fileList(files []string) string {
	shown := files[:min(len(files), shownFiles)]
	s := "`" + strings.Join(shown, "`, `") + "`"
	if rest := len(files) - len(shown); rest > 0 {
		s += fmt.Sprintf(" and %d more", rest)
	}
	return s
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
	blocked := testsGone(files, gones, isTest)
	if len(blocked) == 0 {
		return "", nil
	}
	branch := c.f.branch()
	open, err := c.f.unapprovedDeletes(branch, blocked)
	if err != nil {
		return reasonTestDelete(blocked, approveTargets(gones, blocked), branch), err
	}
	if len(open) == 0 {
		return "", nil
	}
	return testDeleteReason(c, open, approveTargets(gones, open), branch)
}

// approveTargets are the command's targets that take an open file away, so
// rm -rf x asks for x, not each file in it.
func approveTargets(gones []gone, open []string) []string {
	var out []string
	for _, g := range gones {
		if !slices.Contains(out, g.from) && slices.ContainsFunc(open, func(f string) bool { return covers(g, f) }) {
			out = append(out, g.from)
		}
	}
	return out
}

// testsGone: main's test files that gones delete or move to a non-test path.
func testsGone(files []string, gones []gone, isTest func(string) bool) []string {
	var out []string
	for _, f := range files {
		for _, g := range gones {
			if covers(g, f) && !isTest(movedTo(g, f)) {
				out = append(out, f)
				break
			}
		}
	}
	return out
}

func (r *Repo) branch() string {
	b, _ := gitx.CurrentBranch(r.root())
	return b
}

// unapprovedDeletes reads the approvals and main's copies only for
// deletions the guard would block, main's copies in one git call.
func (r *Repo) unapprovedDeletes(branch string, files []string) ([]string, error) {
	if branch == "" {
		return files, nil
	}
	approved, err := r.WorkDir().LoadApprovals(branch)
	if err != nil || len(approved) == 0 {
		return files, err
	}
	objs, err := gitx.MainFiles(r.root(), files)
	if err != nil {
		return files, err
	}
	return openDeletes(files, objs, r.counted(branch, approved)), nil
}

// openDeletes are the files no approval holds for deleting as main has
// them (objs, in files' order).
func openDeletes(files []string, objs []gitx.Object, approved []state.Approval) []string {
	var open []string
	for i, f := range files {
		if objs[i].Type != "blob" || !state.Approved(approved, state.TestItem(f, objs[i].Data)) {
			open = append(open, f)
		}
	}
	return open
}

// counted are the approvals the hook counts: a signed one needs a key of
// main's as the hook's cache has it. The hook can't know whether main is
// the remote's; reeve done checks that before it pushes.
func (r *Repo) counted(branch string, approved []state.Approval) []state.Approval {
	return state.Trusted(approved, branch, r.Settings.Signers(), true)
}

// mayHoldTest: a plain path that isn't a test file and isn't a folder holds
// none; a glob or a folder might.
func mayHoldTest(f facts, target string, isTest func(string) bool) bool {
	return hasMeta(target) || isTest(target) || f.isDir(path.Join(f.root(), target))
}

// covers: g takes file away, or the folder it is in.
func covers(g gone, file string) bool {
	if g.literal {
		return file == g.from || strings.HasPrefix(file, g.from+"/")
	}
	return config.Covers(g.from, file)
}

// movedTo is where file lands when g moves it; "" when g deletes it. A
// glob's match keeps its own name only when it goes into a folder.
func movedTo(g gone, file string) string {
	glob := hasMeta(g.from) && !g.literal
	switch {
	case g.to == "":
		return ""
	case glob && !g.into:
		return g.to
	case glob:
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

func hasMeta(s string) bool { return strings.ContainsAny(s, "*?[{") }

func quoteMeta(s string) string {
	if !strings.ContainsAny(s, `*?[]{}\`) {
		return s
	}
	var b strings.Builder
	for i := range len(s) { // by byte: s may be part of a character
		if strings.IndexByte(`*?[]{}\`, s[i]) >= 0 {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
