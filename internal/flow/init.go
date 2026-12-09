package flow

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/stacks"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
)

type InitOptions struct {
	Dir   string
	Level config.Level
	// Provider is "" to ask on a terminal (no plugin without one).
	Provider string
	// GitHooks: in a clone of a repo reeve is already set up in, init does only
	// that. A first init installs them unless NoGitHooks.
	GitHooks bool
	// NoGitHooks: this clone goes without; alone, in a repo already set up,
	// init does only that.
	NoGitHooks bool
	// Plugins, in a repo reeve is already set up in: init only enables the
	// plugins of main's providers for this clone.
	Plugins bool
	// PluginDir is the folder reeve's install keeps its plugins in, or "".
	PluginDir string
	TTY       bool   // asks which plugins to install on a terminal
	Self      string // this reeve's path, to warn when PATH runs another; "" skips it
	// LookPath finds a program on PATH; nil is runx.LookPath.
	LookPath func(string) (string, error)
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
}

func (o InitOptions) lookPath(name string) (string, error) {
	if o.LookPath == nil {
		return runx.LookPath(name)
	}
	return o.LookPath(name)
}

// initReport is what reeve init found and did, for its summary.
type initReport struct {
	level     config.Level
	chosen    []string
	providers []*provider.Provider
	taken     []suggestion // the suggested commands taken on the terminal
	left      []suggestion // the ones not taken, for the summary
	tests     []string     // the recognised stacks' test globs
	noReview  bool         // asked, and writes reviewers: []
	// Set while applying.
	hasBlock  bool
	hooks     []string
	hooksNote string
}

// Init sets reeve up in the repo containing o.Dir. It never commits.
func Init(o InitOptions) error {
	root, err := gitx.RepoRoot(o.Dir)
	if err != nil {
		return err
	}
	initErr := config.Initialized(root)
	if o.Plugins {
		return pluginsAlone(root, initErr, o)
	}
	if initErr == nil && (o.GitHooks || o.NoGitHooks) {
		return hooksAlone(root, o)
	}
	if err := initRefusal(gatherRefusal(root, initErr)); err != nil {
		return err
	}
	recs := stacks.Recognise(root)
	a, err := askInit(o, suggestions(recs))
	if err != nil {
		return err
	}
	for _, p := range provider.Of(a.chosen) {
		if err := p.Driver.CheckInstall(root); err != nil {
			return err
		}
	}
	r := initReport{level: o.Level, chosen: a.chosen, providers: provider.Of(a.chosen), noReview: a.noReview, taken: a.taken, left: a.left, tests: testGlobs(recs)}
	if err := applyInit(root, o, &r); err != nil {
		return err
	}
	if msg := pathClash(o.Self, o.lookPath); msg != "" {
		fmt.Fprint(o.Stderr, msg)
	}
	fmt.Fprint(o.Stdout, initSummary(r))
	return nil
}

// initAnswers are what init asks on a terminal, before it writes anything.
type initAnswers struct {
	chosen      []string
	noReview    bool
	taken, left []suggestion
}

// askInit: the plugin multi-select reads stdin unbuffered, so the questions
// after it share one reader.
func askInit(o InitOptions, sugs []suggestion) (initAnswers, error) {
	chosen, err := chooseProviders(o.Provider, o.TTY, o.Stdin, o.Stdout)
	if err != nil {
		return initAnswers{}, err
	}
	in := bufio.NewReader(o.Stdin)
	a := initAnswers{chosen: chosen, noReview: askNoReview(o, in, chosen), left: sugs}
	if o.TTY {
		a.taken, a.left = askStacks(in, o.Stdout, sugs)
	}
	return a, nil
}

func initFiles(r initReport) (map[string]string, error) {
	cfg, err := renderConfig(r)
	if err != nil {
		return nil, err
	}
	return map[string]string{config.ConfigPath: cfg}, nil
}

// applyInit makes the changes; a failure undoes them all.
func applyInit(root string, o InitOptions, r *initReport) (err error) {
	tx := newInitTx(root, o.PluginDir, r.providers, !o.NoGitHooks)
	defer func() {
		if err != nil {
			tx.rollback(o.Stderr)
		}
	}()
	files, err := initFiles(*r)
	if err != nil {
		return err
	}
	if err := tx.writeFiles(files); err != nil {
		return err
	}
	block, err := reevesync.UpdateGitignore(root, r.chosen, o.Stderr)
	if err != nil {
		return err
	}
	tx.gitignoreCreated, r.hasBlock = block.Created, block.Present
	if err := tx.install(r.providers); err != nil {
		return err
	}
	if r.hooks, r.hooksNote, err = applyGitHooks(root, o); err != nil {
		return err
	}
	return writeInitRecord(root, tx.record())
}

func applyGitHooks(root string, o InitOptions) (hooks []string, note string, err error) {
	if o.NoGitHooks {
		return nil, "\nNo git hooks in this clone (--no-git-hooks): git won't stop a push that skips reeve done or an agent moving main.", reevesync.OptOutGitHooks(root)
	}
	hooks, err = reevesync.InstallGitHooks(root)
	note, err = hooksPathNote(err, o.GitHooks)
	return hooks, note, err
}

// hooksPathNote: another tool's hooks folder is a note, unless the hooks
// were asked for.
func hooksPathNote(err error, asked bool) (note string, _ error) {
	if errors.Is(err, reevesync.ErrHooksPath) && !asked {
		return "\nNo reeve git hooks: " + err.Error() + ".", nil
	}
	return "", err
}

// hooksAlone: in a repo reeve is already set up in, --git-hooks and
// --no-git-hooks change only this clone's hooks.
func hooksAlone(root string, o InitOptions) error {
	if o.GitHooks {
		return initGitHooks(root, o.Stdout)
	}
	return noGitHooks(root, o.Stdout)
}

// pluginsAlone: in a repo reeve is already set up in, each clone enables
// the plugins of main's providers for itself. It also moves a plugin to the
// one in reeve's own folder, so it follows each upgrade of reeve.
func pluginsAlone(root string, initErr error, o InitOptions) error {
	if initErr != nil {
		return initErr
	}
	l, err := config.Load(root)
	if err != nil {
		return err
	}
	ps := provider.Of(l.Providers)
	for _, p := range ps {
		if err := p.Driver.CheckInstall(root); err != nil {
			return err
		}
		if _, err := p.Driver.Install(root, o.PluginDir); err != nil {
			return err
		}
		fmt.Fprintf(o.Stdout, "plugin   enabled for this repo (%s)\n", p.Name)
	}
	if len(ps) == 0 {
		fmt.Fprintln(o.Stdout, "no plugin to enable: .reeve/config.yaml on main names no providers")
	}
	return nil
}

// noGitHooks: this clone goes without reeve's git hooks, and drift stops asking.
func noGitHooks(root string, w io.Writer) error {
	removed, err := reevesync.RemoveGitHooks(root)
	if err != nil {
		return err
	}
	if err := reevesync.OptOutGitHooks(root); err != nil {
		return err
	}
	for _, h := range removed {
		fmt.Fprintf(w, "removed  %s\n", h)
	}
	fmt.Fprintln(w, "No reeve git hooks in this clone: git won't stop a push that skips reeve done or an agent moving main. reeve init --git-hooks puts them back.")
	return nil
}

// initGitHooks: in a repo reeve is already set up in, each clone installs its
// own hooks.
func initGitHooks(root string, w io.Writer) error {
	hooks, err := reevesync.InstallGitHooks(root)
	if err != nil {
		return err
	}
	fmt.Fprint(w, gitHooksText(hooks))
	return nil
}

// refusalFacts are what reeve init checks before it changes anything.
type refusalFacts struct {
	branch      string
	branchErr   error
	initErr     error    // config.Initialized's
	uncommitted []string // reeve's files on disk though main has none
}

func gatherRefusal(root string, initErr error) refusalFacts {
	f := refusalFacts{initErr: initErr}
	f.branch, f.branchErr = gitx.CurrentBranch(root)
	if fsx.Present(filepath.Join(root, config.ConfigPath)) {
		f.uncommitted = append(f.uncommitted, config.ConfigPath)
	}
	return f
}

func initRefusal(f refusalFacts) error {
	main := gitx.DefaultBranch
	if f.branchErr != nil || f.branch != main {
		on := f.branch
		if on == "" {
			on = "a detached HEAD"
		}
		return fmt.Errorf("reeve init writes the first .reeve/ for %s, and you commit it there yourself; switch to %s first (you are on %s)", main, main, on)
	}
	switch {
	case f.initErr == nil:
		return fmt.Errorf("reeve is already set up in this repo (%s has %s); to refresh reeve's .gitignore block for a newer reeve, use `reeve init --upgrade` on a branch (%s)", main, config.ConfigPath, reevesync.UpgradeHint)
	case errors.Is(f.initErr, gitx.ErrNoRef):
		return fmt.Errorf("%s has no commits yet; make the first one (git commit --allow-empty -m %q), then run reeve init", main,
			gitx.Message{Type: "chore", Subject: "initial commit"}.Text(defaultConventional()))
	case !errors.Is(f.initErr, config.ErrNotInitialized):
		return f.initErr
	case len(f.uncommitted) > 0:
		return fmt.Errorf("%s exists but is uncommitted (from an earlier reeve init?); commit it on %s, or delete .reeve/ and run reeve init again", f.uncommitted[0], main)
	}
	return nil
}

// defaultConventional: a new repo's config leaves commits: to the default.
func defaultConventional() bool {
	d, err := config.Defaults()
	return err != nil || d.Commits != config.Plain
}
