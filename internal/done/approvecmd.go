package done

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

type ApproveOptions struct {
	Dir    string
	Branch string // "" is the current branch
	// TestDeletes are test files main has to approve deleting beforehand.
	TestDeletes []string
	Stdin       io.Reader
	Stdout      io.Writer
	TTY         bool // a human at a terminal; reeve approve asks nothing else
	Now         func() time.Time
}

// errNoTerminal: only a human at a terminal approves.
var errNoTerminal = errors.New("reeve approve asks the human on a terminal; an agent can't approve")

// Approve is reeve approve: it shows what the last reeve done left waiting
// for the branch, or with TestDeletes the test files to approve deleting
// beforehand, asks one y/N, and keeps the yes for reeve done and the hooks.
// It runs no check, so it works at any time, from the main checkout or any
// of its worktrees (they share .git/reeve/).
func Approve(o ApproveOptions) (int, error) {
	t, err := approveTarget(o)
	if err != nil {
		return ExitFail, err
	}
	approved, err := t.work.LoadApprovals(t.branch)
	if err != nil {
		return ExitFail, err
	}
	var a asking
	if len(o.TestDeletes) > 0 {
		var ps []string
		if ps, err = repoPaths(t.root, absPaths(o.Dir, o.TestDeletes)); err == nil {
			a, err = testDeletesAsking(t, ps)
		}
	} else {
		a, err = pendingAsking(t)
	}
	if err != nil {
		return ExitFail, err
	}
	return confirm(o, t, approved, a)
}

// asking is what reeve approve puts to the human.
type asking struct {
	items  []item
	header string // above the items
	after  string // after a yes
}

func pendingAsking(t target) (asking, error) {
	p, err := loadPending(t.work, t.branch)
	if err != nil {
		return asking{}, err
	}
	if err := stalePending(p, t.tip, t.branch); err != nil {
		return asking{}, err
	}
	return asking{
		items:  p.Items,
		header: fmt.Sprintf("What reeve done left waiting on %s at %s:", t.branch, short(p.Head)),
		after:  fmt.Sprintf("The next reeve done on %s pushes if all else passes.", t.branch),
	}, nil
}

// testDeletesAsking: each target is a test file main has, or a folder or
// glob that holds some; the approval holds for each as main has it now.
func testDeletesAsking(t target, targets []string) (asking, error) {
	settings, err := config.Load(t.root)
	if err != nil {
		return asking{}, err
	}
	files, err := gitx.ListFiles(t.root, gitx.BranchRef(gitx.DefaultBranch))
	if err != nil {
		return asking{}, err
	}
	paths, err := testsUnder(files, targets, settings.IsTestFile)
	if err != nil {
		return asking{}, err
	}
	specs := make([]string, len(paths))
	for i, p := range paths {
		specs[i] = gitx.BranchRef(gitx.DefaultBranch) + ":" + p
	}
	objs, err := gitx.Objects(t.root, specs...)
	if err != nil {
		return asking{}, err
	}
	onMain := map[string][]byte{}
	for i, p := range paths {
		onMain[p] = objs[i].Data
	}
	return asking{
		items:  testItems(paths, onMain),
		header: fmt.Sprintf("Test files main has that %s may delete or rename away:", t.branch),
		after:  "The agent may delete them now; reeve done won't ask about them again.",
	}, nil
}

// testsUnder: main's test files the targets cover, each once; a target that
// covers none is an error.
func testsUnder(files, targets []string, isTest func(string) bool) ([]string, error) {
	var out []string
	for _, tg := range targets {
		found := false
		for _, f := range files {
			if isTest(f) && config.Covers(tg, f) {
				found = true
				if !slices.Contains(out, f) {
					out = append(out, f)
				}
			}
		}
		switch {
		case found:
		case slices.Contains(files, tg):
			return nil, fmt.Errorf("%s isn't a test file by main's tests: globs, so deleting it needs no approval", tg)
		default:
			return nil, fmt.Errorf("%s isn't a test file on %s, nor a folder or glob that holds one", tg, gitx.DefaultBranch)
		}
	}
	return out, nil
}

// absPaths makes the paths absolute from dir, with symlinks in their
// folders resolved as git resolves the repo's root; the files themselves may
// be gone already. A glob's folders are resolved up to its first pattern.
func absPaths(dir string, ps []string) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		lit, rest := filepath.Dir(p), filepath.Base(p)
		for hasGlob(lit) {
			lit, rest = filepath.Dir(lit), filepath.Join(filepath.Base(lit), rest)
		}
		out[i] = filepath.Join(fsx.Real(lit), rest)
	}
	return out
}

func hasGlob(s string) bool { return strings.ContainsAny(s, "*?[{") }

// repoPaths: the absolute paths as slash paths from root, each once.
func repoPaths(root string, abs []string) ([]string, error) {
	var out []string
	for _, p := range abs {
		rel, err := filepath.Rel(root, p)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("%s isn't a file in the repository at %s", p, root)
		}
		if rel = filepath.ToSlash(rel); !slices.Contains(out, rel) {
			out = append(out, rel)
		}
	}
	return out, nil
}

// confirm asks one y/N for what no approval holds for yet, and keeps a yes.
func confirm(o ApproveOptions, t target, approved []state.Approval, a asking) (int, error) {
	waiting := unapproved(a.items, approved)
	if len(waiting) == 0 {
		fmt.Fprintf(o.Stdout, "Nothing on %s waits for your approval.\n", t.branch)
		return ExitOK, nil
	}
	if !o.TTY {
		return ExitFail, errNoTerminal
	}
	fmt.Fprintln(o.Stdout, a.header)
	fmt.Fprint(o.Stdout, view(waiting))
	prompt := fmt.Sprintf("\nApprove %s on %s? [y/N] ", parts(waiting), t.branch)
	if !runx.Yes(runx.Ask(bufio.NewReader(o.Stdin), o.Stdout, prompt)) {
		fmt.Fprintln(o.Stdout, "Not approved; nothing was kept.")
		return ExitFail, nil
	}
	if err := t.work.SaveApprovals(t.branch, withApprovals(approved, waiting, o.Now().Format("2006-01-02 15:04"))); err != nil {
		return ExitFail, err
	}
	fmt.Fprintf(o.Stdout, "Approved %d %s. %s\n", len(waiting), textx.Plural(len(waiting), "item", "items"), a.after)
	return ExitOK, nil
}

// target is the branch to approve for, its tip and the repo's working dir.
type target struct {
	root   string
	work   *state.WorkDir
	branch string
	tip    string
}

func approveTarget(o ApproveOptions) (target, error) {
	root, err := gitx.RepoRoot(o.Dir)
	if err != nil {
		return target{}, err
	}
	t := target{root: root, branch: o.Branch}
	if t.branch == "" {
		if t.branch, err = gitx.CurrentBranch(root); errors.Is(err, gitx.ErrDetached) {
			return target{}, errors.New("HEAD is detached; name the session branch: reeve approve <branch>")
		} else if err != nil {
			return target{}, err
		}
	}
	if t.branch == "" || t.branch == gitx.DefaultBranch {
		return target{}, fmt.Errorf("name the session branch: reeve approve <branch>")
	}
	if t.tip, err = gitx.RevParse(root, gitx.BranchRef(t.branch)); err != nil {
		return target{}, fmt.Errorf("no branch %s", t.branch)
	}
	t.work, err = state.Open(root)
	return t, err
}

// stalePending: what waits was found on the commit the last reeve done
// checked; after another commit the human would approve content they don't
// see on the branch.
func stalePending(p pendingFile, tip, branch string) error {
	if len(p.Items) == 0 || p.Head == tip {
		return nil
	}
	return fmt.Errorf("the last reeve done on %s checked %s, but the branch is at %s now; run reeve done there again (the agent does), then reeve approve",
		branch, short(p.Head), short(tip))
}

// withApprovals adds the items to what was approved before.
func withApprovals(approved []state.Approval, items []item, when string) []state.Approval {
	out := append([]state.Approval(nil), approved...)
	for _, it := range items {
		out = append(out, state.Approval{Key: it.Key, Shown: it.Shown, When: when})
	}
	return out
}
