package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/flow"
	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/runx"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
)

func init() {
	commands["init"] = command{"set reeve up in this repo (files, .gitignore block, plugin)", runInit}
	commands["status"] = command{"list this repo's reeve sessions", runStatus}
	commands["clean"] = command{"remove worktrees and branches of merged reeve sessions", runClean}
	commands["remove"] = command{"take reeve out of this repo (human-only, asks y/N)", runRemove}
	commands["start"] = command{"start a session: reeve start <slug> --type feature|fix|chore", runStart}
}

// parseInterspersed allows flags before or after the positional arguments.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		if args[0] == "--" {
			return append(pos, args[1:]...), nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func runStart(h host, dir string, args []string, stdout, stderr io.Writer) int {
	const use = "usage: reeve start <slug> --type feature|fix|chore"
	fs := newFlags("start", stderr)
	typ := fs.String("type", "", "task type: feature, fix or chore")
	pos, err := parseInterspersed(fs, args)
	if err != nil {
		return parseExit(fs, err, stdout)
	}
	if len(pos) != 1 || *typ == "" {
		return usageErr(stderr, "start", use)
	}
	err = flow.Start(flow.StartOptions{Dir: dir, Slug: pos[0], Type: *typ, Agent: h.inAgent(),
		AgentTools: agentTools(os.Getenv, provider.All()), Stdout: stdout})
	if errors.Is(err, flow.ErrUsage) {
		return usageErr(stderr, "start", strings.TrimPrefix(err.Error(), "usage: ")+"\n"+use)
	}
	if err != nil {
		return fail(stderr, "start", err)
	}
	return exitOK
}

// self is this reeve's path, or "" when the system can't say.
func self() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// initFlagsClash: --upgrade and --plugins each stand alone, and the git
// hooks are either wanted or not.
func initFlagsClash(fs *flag.FlagSet, upgrade, plugins, gitHooks, noGitHooks bool) bool {
	n := 0
	fs.Visit(func(*flag.Flag) { n++ })
	return (upgrade || plugins) && n > 1 || gitHooks && noGitHooks
}

// shareDir is the folder reeve's install keeps its plugins in: share/reeve
// beside the bin folder of the reeve on PATH, the one the plugins' hooks
// run, when it holds a marketplace. Symlinks stay as they are, so the path
// outlives an upgrade (as Homebrew's /opt/homebrew/share/reeve does).
func shareDir(lookPath func(string) (string, error), present func(string) bool) string {
	bin, err := lookPath("reeve")
	if err != nil {
		return ""
	}
	dir := shareOf(bin)
	if dir == "" || !present(filepath.Join(dir, ".claude-plugin", "marketplace.json")) {
		return ""
	}
	return dir
}

// shareOf is <prefix>/share/reeve for <prefix>/bin/reeve; "" for a relative path.
func shareOf(bin string) string {
	if !filepath.IsAbs(bin) {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Dir(bin)), "share", "reeve")
}

// newFlags reports errors to stderr and never exits by itself.
func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("reeve "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {} // parseExit prints the usage
	return fs
}

// isHelp accepts every spelling of help that the flag package does.
func isHelp(arg string) bool {
	switch arg {
	case "-h", "-help", "--help", "--h":
		return true
	}
	return false
}

// parseExit: --help prints the usage to stdout and exits 0; any other error
// is already on stderr, gets the usage after it and exits 2.
func parseExit(fs *flag.FlagSet, err error, stdout io.Writer) int {
	out, code := stdout, exitOK
	if !errors.Is(err, flag.ErrHelp) {
		out, code = fs.Output(), exitUsage
	}
	errOut := fs.Output()
	fs.SetOutput(out)
	fmt.Fprintf(out, "Usage of %s:\n", fs.Name())
	fs.PrintDefaults()
	fs.SetOutput(errOut)
	return code
}

func fail(stderr io.Writer, name string, err error) int {
	fmt.Fprintf(stderr, "reeve %s: %v\n", name, err)
	return exitFail
}

func usageErr(stderr io.Writer, name, msg string) int {
	fmt.Fprintf(stderr, "reeve %s: %s\n", name, msg)
	return exitUsage
}

func runInit(h host, dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("init", stderr)
	level := fs.String("level", string(config.Standard), "quality level: standard or strict")
	provider := fs.String("provider", "", "install the plugin for these providers ("+strings.Join(flow.ProviderFlagValues(), ", ")+"; several joined with commas); asked on a terminal when not given")
	gitHooks := fs.Bool("git-hooks", false, "install git hooks in this clone, which a first init does anyway: pre-commit runs reeve check, pre-push lets only reeve done push a session branch or an agent's push, reference-transaction keeps an agent from moving main (alone, in a repo already set up: only the hooks)")
	noGitHooks := fs.Bool("no-git-hooks", false, "no git hooks in this clone (alone, in a repo already set up: removes them)")
	upgrade := fs.Bool("upgrade", false, "rewrite reeve's .gitignore block for this reeve and the providers in .reeve/config.yaml (on a branch)")
	plugins := fs.Bool("plugins", false, "in a repo already set up: only enable the plugins of the providers in .reeve/config.yaml for this clone, read from this reeve's install")
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 0 || initFlagsClash(fs, *upgrade, *plugins, *gitHooks, *noGitHooks) {
		return usageErr(stderr, "init", "usage: reeve init [--level standard|strict] [--provider "+strings.Join(flow.ProviderFlagValues(), "|")+"[,…]] [--git-hooks|--no-git-hooks] | reeve init --upgrade | reeve init --plugins")
	}
	if *upgrade {
		if err := reevesync.Upgrade(reevesync.UpgradeOptions{Dir: dir, Stdout: stdout, Stderr: stderr}); err != nil {
			return fail(stderr, "init", err)
		}
		return exitOK
	}
	if !config.Level(*level).Valid() {
		return usageErr(stderr, "init", fmt.Sprintf("level %q is not one of standard, strict", *level))
	}
	if _, err := flow.ParseProviderFlag(*provider); err != nil {
		return usageErr(stderr, "init", err.Error())
	}
	if err := flow.Init(flow.InitOptions{Dir: dir, Level: config.Level(*level), Provider: *provider, GitHooks: *gitHooks, NoGitHooks: *noGitHooks,
		Plugins: *plugins, PluginDir: shareDir(runx.LookPath, fsx.Present),
		TTY: h.tty, Self: self(), LookPath: runx.LookPath, Stdin: os.Stdin, Stdout: stdout, Stderr: stderr}); err != nil {
		return fail(stderr, "init", err)
	}
	return exitOK
}

func runRemove(h host, dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("remove", stderr)
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 0 {
		return usageErr(stderr, "remove", "usage: reeve remove")
	}
	err := flow.Remove(flow.RemoveOptions{Dir: dir, TTY: h.tty, Stdin: os.Stdin, Stdout: stdout})
	switch {
	case err == nil:
		return exitOK
	case err == flow.ErrAborted: // the human said no; already reported
		return exitFail
	}
	return fail(stderr, "remove", err)
}

func runClean(_ host, dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("clean", stderr)
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 0 {
		return usageErr(stderr, "clean", "usage: reeve clean")
	}
	if err := flow.Clean(flow.CleanOptions{Dir: dir, Stdout: stdout}); err != nil {
		return fail(stderr, "clean", err)
	}
	return exitOK
}

func runStatus(_ host, dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("status", stderr)
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 0 {
		return usageErr(stderr, "status", "usage: reeve status")
	}
	if err := flow.Status(flow.StatusOptions{Dir: dir, Stdout: stdout}); err != nil {
		return fail(stderr, "status", err)
	}
	return exitOK
}
