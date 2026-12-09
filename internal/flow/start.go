package flow

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/state"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
)

// ErrUsage marks an error in the command line (exit 2).
var ErrUsage = errors.New("usage")

type StartOptions struct {
	Dir    string
	Slug   string
	Type   string
	Stdout io.Writer
}

func BranchName(typ, slug string) string { return typ + "/" + slug }

// WorktreePath is ../<repo>-worktrees/<slug>/ next to the main worktree.
func WorktreePath(mainWorktree, slug string) string {
	return filepath.Join(filepath.Dir(mainWorktree), filepath.Base(mainWorktree)+"-worktrees", slug)
}

// Start makes the session's branch and worktree and prints how to launch
// the agent there.
func Start(o StartOptions) error {
	if err := argsRefusal(o.Type, o.Slug); err != nil {
		return err
	}
	if !gitx.ValidBranchName(o.Dir, BranchName(o.Type, o.Slug)) {
		return fmt.Errorf("%w: slug %q doesn't make a valid branch name", ErrUsage, o.Slug)
	}
	f, err := gatherStart(o.Dir, o.Slug)
	if err != nil {
		return err
	}
	if err := startRefusal(f); err != nil {
		return err
	}
	branch := BranchName(o.Type, o.Slug)
	if err := createSession(f.repo, f.wt, branch, o.Type); err != nil {
		return err
	}
	// Before the report reads them, so it names only what is still missing.
	refreshed, refreshErr := reevesync.RefreshGitHooks(f.repo)
	r := gatherStartReport(f, branch, o.Type)
	r.hooksRefreshed, r.refreshErr = len(refreshed) > 0, refreshErr
	fmt.Fprint(o.Stdout, startReport(r))
	return nil
}

// argsRefusal checks the type and that the slug makes one folder.
func argsRefusal(typ, slug string) error {
	if !state.ValidType(typ) {
		return fmt.Errorf("%w: --type must be one of %s", ErrUsage, strings.Join(state.TaskTypes, "|"))
	}
	if slug == "" || strings.ContainsAny(slug, `/\`) || strings.HasPrefix(slug, ".") || strings.HasPrefix(slug, "-") {
		return fmt.Errorf("%w: slug %q must be one path segment, not starting with . or -", ErrUsage, slug)
	}
	return nil
}

// startFacts are what reeve start checks in the repo before it changes anything.
type startFacts struct {
	slug      string
	loadErr   error
	providers []string
	repo      string // the main worktree
	taken     string // the branch already named after the slug, of any type
	wt        string
	wtPresent bool
}

// gatherStart stops at a config that doesn't load: nothing else matters then.
func gatherStart(dir, slug string) (startFacts, error) {
	f := startFacts{slug: slug}
	l, err := config.Load(dir)
	if err != nil {
		f.loadErr = err
		return f, nil
	}
	f.providers = l.Providers
	if f.repo, err = gitx.MainWorktree(dir); err != nil {
		return f, err
	}
	for _, t := range state.TaskTypes {
		ok, err := gitx.BranchExists(f.repo, BranchName(t, slug))
		if err != nil {
			return f, err
		}
		if ok {
			f.taken = BranchName(t, slug)
			break
		}
	}
	f.wt = WorktreePath(f.repo, slug)
	f.wtPresent = fsx.Present(f.wt)
	return f, nil
}

func startRefusal(f startFacts) error {
	switch {
	case errors.Is(f.loadErr, config.ErrNotOnMain):
		return f.loadErr
	case errors.Is(f.loadErr, config.ErrNotInitialized):
		return fmt.Errorf("%w; run `reeve init` on %s and commit it first", f.loadErr, gitx.DefaultBranch)
	case f.loadErr != nil:
		return f.loadErr
	case f.taken != "":
		return fmt.Errorf("a session %q exists already (branch %s); pick another slug", f.slug, f.taken)
	case f.wtPresent:
		return fmt.Errorf("%s exists already; pick another slug", f.wt)
	}
	return nil
}

// createSession branches from main into a new worktree, or leaves nothing
// half made: no worktree, branch or reeve keys.
func createSession(repo, wt, branch, typ string) (err error) {
	base, err := gitx.RevParse(repo, gitx.BranchRef(gitx.DefaultBranch))
	if err != nil {
		return err
	}
	if err := gitx.AddWorktree(repo, wt, branch, base); err != nil {
		return err
	}
	defer func() {
		if err == nil {
			return
		}
		gitx.RemoveWorktree(repo, wt, true)
		gitx.DeleteBranch(repo, branch)
		state.UnsetType(repo, branch)
		if parent := filepath.Dir(wt); parent == filepath.Dir(WorktreePath(repo, "x")) {
			os.Remove(parent) // only if empty
		}
		err = fmt.Errorf("%w (the new worktree and branch were removed again)", err)
	}()
	if err := copySettings(repo, wt); err != nil {
		return err
	}
	if err := state.SetType(repo, branch, typ); err != nil {
		return err
	}
	if err := state.SetBase(repo, branch, base); err != nil {
		return err
	}
	return clearEarlierSession(repo, branch)
}

// clearEarlierSession removes the findings and answers of an earlier session
// on the same branch name: they stay in .git/reeve/ (clean keeps working
// files), and their ids would carry over.
func clearEarlierSession(repo, branch string) error {
	w, err := state.Open(repo)
	if err != nil {
		return err
	}
	for _, f := range []string{w.Review(branch), w.Answers(branch), w.Passed(branch), w.Declined(branch), w.Outcome(branch)} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// startReportFacts are what reeve start reports once the session is made.
type startReportFacts struct {
	branch, typ, wt string
	providers       []*provider.Provider
	hooksMissing    bool
	hooksRefreshed  bool  // an older reeve's hooks were rewritten
	refreshErr      error // rewriting them failed
}

func gatherStartReport(f startFacts, branch, typ string) startReportFacts {
	r := startReportFacts{branch: branch, typ: typ, wt: f.wt, providers: provider.Of(f.providers)}
	installed, stale := reevesync.GitHooks(f.repo)
	r.hooksMissing = stale || !installed && reevesync.GitHooksWanted(f.repo)
	return r
}

func startReport(r startReportFacts) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Started %s (type %s) in %s\n", r.branch, r.typ, r.wt)
	for _, line := range launchLines(r.wt, r.providers) {
		b.WriteString("  " + line + "\n")
	}
	if r.hooksRefreshed && r.refreshErr == nil {
		b.WriteString("Updated reeve's git hooks in this clone to this reeve's.\n")
	}
	// A failure may come after some were updated, and its fix adds a
	// missing hook too, so it is the one line about the hooks.
	switch {
	case r.refreshErr != nil:
		fmt.Fprintf(&b, "reeve couldn't update its git hooks in this clone (%v): reeve init --git-hooks updates them.\n", r.refreshErr)
	case r.hooksMissing:
		b.WriteString("reeve's git hooks are missing in this clone, so git won't stop a push that skips reeve done or an agent moving main: reeve init --git-hooks adds them.\n")
	}
	return b.String()
}

// launchLines gives one line per provider, or just the cd without one.
func launchLines(wt string, ps []*provider.Provider) []string {
	switch len(ps) {
	case 0:
		return []string{"cd " + wt}
	case 1:
		return []string{fmt.Sprintf("cd %s && %s", wt, ps[0].Launch)}
	}
	var out []string
	for _, p := range ps {
		out = append(out, fmt.Sprintf("cd %s && %s    (%s)", wt, p.Launch, p.Name))
	}
	return out
}

// copySettings copies the providers' untracked local files in: without
// them the session would run without the plugin.
func copySettings(repo, wt string) error {
	for _, f := range allLocalFiles() {
		data, err := os.ReadFile(filepath.Join(repo, f))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		dst := filepath.Join(wt, f)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
