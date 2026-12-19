package flow

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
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
	Dir  string
	Slug string
	Type string
	// Agent: an agent runs reeve start, so it is told to move into the
	// worktree rather than how a human launches a new agent there.
	Agent bool
	// AgentTools are the providers the environment names as the agent's
	// tool; only their way of moving in is printed, when the repo lists one.
	AgentTools []string
	Stdout     io.Writer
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
	// Hooks first: an older reeve's would refuse an agent's sync of main.
	synced, refreshed, refreshErr := prepareMain(o.Dir)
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
	r := gatherStartReport(f, branch, o.Type)
	r.synced = synced
	if r.agent = o.Agent; r.agent {
		r.providers = ownTools(r.providers, o.AgentTools)
	}
	r.hooksRefreshed, r.refreshErr = len(refreshed) > 0, refreshErr
	fmt.Fprint(o.Stdout, startReport(r))
	runSetup(f.wt, f.setup, setupLog(f.repo, branch), o.Stdout)
	return nil
}

// prepareMain refreshes an older reeve's git hooks, then brings main up to
// the remote's main, so the session starts from what was merged there.
func prepareMain(dir string) (synced string, refreshed []string, refreshErr error) {
	repo, err := gitx.MainWorktree(dir)
	if err != nil {
		return "", nil, nil
	}
	refreshed, refreshErr = reevesync.RefreshGitHooks(repo)
	synced, _ = syncMain(repo)
	return synced, refreshed, refreshErr
}

// argsRefusal checks the type and that the slug makes one folder.
func argsRefusal(typ, slug string) error {
	if err := typeRefusal(typ); err != nil {
		return err
	}
	if slug == "" || strings.ContainsAny(slug, `/\`) || strings.HasPrefix(slug, ".") || strings.HasPrefix(slug, "-") {
		return fmt.Errorf("%w: slug %q must be one path segment, not starting with . or -", ErrUsage, slug)
	}
	return nil
}

func typeRefusal(typ string) error {
	if !state.ValidType(typ) {
		return fmt.Errorf("%w: --type must be one of %s", ErrUsage, strings.Join(state.TaskTypes, "|"))
	}
	return nil
}

// startFacts are what reeve start checks in the repo before it changes anything.
type startFacts struct {
	slug      string
	loadErr   error
	providers []string
	setup     []config.Line // main's, run in the new worktree
	repo      string        // the main worktree
	taken     string        // the branch already named after the slug, of any type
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
	f.setup = l.Commands.Of(config.SetupSlot)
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
	case f.loadErr != nil:
		return loadRefusal(f.loadErr)
	case f.taken != "":
		return fmt.Errorf("a session %q exists already (branch %s); pick another slug", f.slug, f.taken)
	case f.wtPresent:
		return fmt.Errorf("%s exists already; pick another slug", f.wt)
	}
	return nil
}

// loadRefusal says how to fix a config that doesn't load.
func loadRefusal(err error) error {
	if errors.Is(err, config.ErrNotInitialized) && !errors.Is(err, config.ErrNotOnMain) {
		return fmt.Errorf("%w; run `reeve init` on %s and commit it first", err, gitx.DefaultBranch)
	}
	return err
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
		removeWorktreesFolder(repo, wt)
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
	for _, f := range []string{w.Review(branch), w.Answers(branch), w.Passed(branch), w.Declined(branch), w.Outcome(branch), w.Pending(branch), w.Approvals(branch), w.SessionTicket(branch), w.SetupLog(branch)} {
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
	agent           bool
	hooksMissing    bool
	hooksRefreshed  bool   // an older reeve's hooks were rewritten
	refreshErr      error  // rewriting them failed
	synced          string // what happened to main, or ""
	here            bool   // reeve start --here: the agent is in wt already
	setup           bool   // main has setup lines
}

func gatherStartReport(f startFacts, branch, typ string) startReportFacts {
	r := startReportFacts{branch: branch, typ: typ, wt: f.wt, providers: provider.Of(f.providers)}
	installed, stale := reevesync.GitHooks(f.repo)
	r.hooksMissing = stale || !installed && reevesync.GitHooksWanted(f.repo)
	return r
}

func startReport(r startReportFacts) string {
	var b strings.Builder
	if r.synced != "" {
		b.WriteString(r.synced + "\n")
	}
	fmt.Fprintf(&b, "Started %s (type %s) in %s\n", r.branch, r.typ, r.wt)
	for _, line := range nextLines(r) {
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

// nextLines say where the work goes on: launch the agent there, or move in;
// a session started here only may need main's setup.
func nextLines(r startReportFacts) []string {
	switch {
	case r.here && r.setup:
		return []string{"Keep working here. If the tool that made this worktree didn't prepare it, reeve setup runs main's setup lines."}
	case r.here:
		return []string{"Keep working here."}
	case r.agent:
		return moveInLines(r.wt, r.providers)
	}
	return launchLines(r.wt, r.providers)
}

// launchLines gives one line per provider, or just the cd without one.
func launchLines(wt string, ps []*provider.Provider) []string {
	return perProvider(ps, func(p *provider.Provider) string {
		if p == nil {
			return "cd " + wt
		}
		return fmt.Sprintf("cd %s && %s", wt, p.Launch)
	})
}

// perProvider gives line(nil) without a provider, line(p) for one, and a
// line each, named, for several.
func perProvider(ps []*provider.Provider, line func(*provider.Provider) string) []string {
	switch len(ps) {
	case 0:
		return []string{line(nil)}
	case 1:
		return []string{line(ps[0])}
	}
	var out []string
	for _, p := range ps {
		out = append(out, fmt.Sprintf("%s    (%s)", line(p), p.Name))
	}
	return out
}

// ownTools keeps the providers named as the agent's tool, or all of them
// when none of those is listed (or nothing named the tool).
func ownTools(ps []*provider.Provider, ids []string) []*provider.Provider {
	var own []*provider.Provider
	for _, p := range ps {
		if slices.Contains(ids, p.ID) {
			own = append(own, p)
		}
	}
	if len(own) == 0 {
		return ps
	}
	return own
}

// neutralMoveIn is for a tool that can't move its session into a worktree.
const neutralMoveIn = "Run every command in {path} (cd there first), and work only there."

// moveInLines tell the agent that ran reeve start to work in the worktree:
// one line per provider, named when there are several. A tool that can leave
// a worktree is first told to leave the one it may still be in: its session
// stays tied to that one, which reeve clean may remove.
func moveInLines(wt string, ps []*provider.Provider) []string {
	return perProvider(ps, func(p *provider.Provider) string {
		s := neutralMoveIn
		if p != nil && p.EnterWorktree != "" {
			s = p.EnterWorktree
		}
		if p != nil && p.LeaveWorktree != "" {
			s = "If this session is still in another worktree, leave it " + p.LeaveWorktree + ". " + s
		}
		return strings.ReplaceAll(s, "{path}", wt)
	})
}

// copySettings copies the providers' untracked local files in: without
// them the session would run without the plugin.
func copySettings(repo, wt string) error {
	for _, f := range allLocalFiles() {
		if err := copyLocalFile(repo, wt, f); err != nil {
			return err
		}
	}
	return nil
}

// copyLocalFile copies f from the clone to the worktree, if the clone has it.
func copyLocalFile(repo, wt, f string) error {
	data, err := os.ReadFile(filepath.Join(repo, f))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	dst := filepath.Join(wt, f)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}
