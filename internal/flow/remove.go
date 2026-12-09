package flow

import (
	"bufio"
	"encoding/json"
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
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/state"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// ErrAborted means the user said no, or there was no terminal to ask on.
var ErrAborted = errors.New("aborted")

type RemoveOptions struct {
	Dir    string
	TTY    bool // without a terminal, remove refuses
	Stdin  io.Reader
	Stdout io.Writer
}

// Remove is human-only: it asks y/N on a terminal and refuses without one.
func Remove(o RemoveOptions) error {
	root, err := gitx.RepoRoot(o.Dir)
	if err != nil {
		return err
	}
	if err := checkRemovable(root); err != nil {
		return err
	}
	nothing, err := cleanSessions(root, o.Stdout)
	if err != nil {
		return err
	}
	plan, err := planRemoval(root)
	if err != nil {
		return err
	}
	plan.print(o.Stdout)
	answer := ""
	if o.TTY {
		fmt.Fprint(o.Stdout, "Remove reeve from this repo? [y/N] ")
		answer, _ = runx.ReadAnswer(bufio.NewReader(o.Stdin))
	}
	say, err := removeGate(o.TTY, answer, nothing)
	if o.TTY {
		fmt.Fprintln(o.Stdout, say) // ends the prompt's line
	}
	if err != nil {
		return err
	}
	if err := plan.apply(root); err != nil {
		return err
	}
	if err := warnUnignoredLocals(root, plan.plugins, o.Stdout); err != nil {
		return err
	}
	msg := gitx.Message{Type: "chore", Subject: "remove reeve"}.Text(plan.commits != config.Plain)
	fmt.Fprintf(o.Stdout, "reeve is removed from this repo.\n\nCommit this on %s yourself (reeve never commits):\n  %s && git commit -m %q\n", gitx.DefaultBranch, plan.addCommand(), msg)
	return nil
}

// removeGate: reeve remove goes ahead only on a terminal and a yes. say is the
// line after the prompt.
func removeGate(tty bool, answer, nothing string) (say string, err error) {
	switch {
	case !tty:
		return "", fmt.Errorf("%w: reeve remove asks y/N and needs a terminal; run it in your terminal. %s", ErrAborted, nothing)
	case !runx.Yes(answer):
		return "\n" + nothing, ErrAborted
	}
	return "", nil
}

func checkRemovable(root string) error {
	branch, _ := gitx.CurrentBranch(root)
	if branch != gitx.DefaultBranch {
		return removableRefusal(branch, nil, nil)
	}
	initErr := config.Initialized(root)
	var list []gitx.Change
	if initErr == nil {
		var err error
		if list, err = gitx.Status(root, gitx.StatusOpts{AllUntracked: true, Ignored: true}, ".reeve"); err != nil {
			return err
		}
	}
	return removableRefusal(branch, initErr, list)
}

// removableRefusal refuses off main, without reeve, and while .reeve/ holds
// anything git doesn't have: .reeve/ goes in full.
func removableRefusal(branch string, initErr error, reeve []gitx.Change) error {
	switch {
	case branch != gitx.DefaultBranch:
		return fmt.Errorf("reeve remove changes files you then commit on %s; switch to %s first", gitx.DefaultBranch, gitx.DefaultBranch)
	case initErr != nil:
		return initErr
	case len(reeve) > 0:
		lines := make([]string, len(reeve))
		for i, c := range reeve {
			lines[i] = c.String()
		}
		return fmt.Errorf(".reeve/ has uncommitted or untracked files that remove would lose; commit or move them first:\n%s", strings.Join(lines, "\n"))
	}
	return nil
}

// cleanSessions refuses while any reeve session is left after cleaning. It
// returns the "nothing removed" line to print when the user says no.
func cleanSessions(root string, w io.Writer) (string, error) {
	// openSessionsError explains the sessions left, gone ones too.
	_, cleaned, err := cleanRepo(root, "", w, false)
	if err != nil {
		return "", err
	}
	nothing := nothingRemoved(cleaned)
	left, err := state.ListSessions(root)
	if err != nil {
		return "", err
	}
	if len(left) > 0 {
		return "", openSessionsError(left, nothing)
	}
	return nothing, nil
}

// After cleaning, "nothing removed" would be untrue.
func nothingRemoved(cleaned int) string {
	if cleaned == 0 {
		return "Nothing removed."
	}
	return fmt.Sprintf("Nothing else removed (%d merged %s cleaned above).", cleaned, textx.Plural(cleaned, "session", "sessions"))
}

func openSessionsError(left []state.Session, nothing string) error {
	var b strings.Builder
	for _, s := range left {
		fmt.Fprintf(&b, "\n  %s (%s)", s.Branch, openReason(s))
	}
	hint := fmt.Sprintf("\nIf %s has a branch's work anyway (its pull request merged a newer version, say), delete it yourself, e.g. `git worktree remove <path>` and `git branch -D %s`.", gitx.DefaultBranch, left[0].Branch)
	return fmt.Errorf("reeve sessions with unmerged work; merge or delete them first:%s%s\n%s", b.String(), hint, nothing)
}

// openReason says why a session is left after cleaning.
func openReason(s state.Session) string {
	switch {
	case s.Merged:
		return "merged, but its worktree has changes or ignored files"
	case s.NotMerged == "":
		return "unmerged"
	case s.Gone:
		return "unmerged, its remote branch gone: " + s.NotMerged
	}
	return "unmerged: " + s.NotMerged
}

type removal struct {
	rec      *initRecord        // nil without reeve init's record
	commits  config.CommitStyle // main's, for the commit reeve suggests
	plugins  []*provider.Provider
	hasBlock bool     // reeve's block in .gitignore
	hasHooks bool     // reeve's git hooks in this clone
	branches []string // branches with reeve keys
	workDir  string
}

func planRemoval(root string) (*removal, error) {
	p := &removal{}
	var err error
	if p.rec, err = readInitRecord(root); err != nil {
		return nil, err
	}
	var configured []string
	if l, err := config.Load(root); err == nil {
		configured = l.Providers
		p.commits = l.Commits
	}
	p.plugins = setUpPlugins(root, configured)
	if p.hasBlock, err = reevesync.HasGitignoreBlock(root); err != nil {
		return nil, err
	}
	if p.branches, err = state.ReeveBranches(root); err != nil {
		return nil, err
	}
	w, err := state.Open(root)
	if err != nil {
		return nil, err
	}
	p.workDir = w.Dir
	p.hasHooks, _ = reevesync.GitHooks(root)
	return p, nil
}

// setUpPlugins is the configured plugins, and any other that is enabled or
// left its local files.
func setUpPlugins(root string, configured []string) []*provider.Provider {
	var plugins []*provider.Provider
	for _, p := range provider.All() {
		if slices.Contains(configured, p.ID) || p.Driver.Enabled(root) || slices.ContainsFunc(p.LocalFiles, func(f string) bool { return fsx.Present(filepath.Join(root, f)) }) {
			plugins = append(plugins, p)
		}
	}
	return plugins
}

func (p *removal) print(w io.Writer) {
	fmt.Fprintln(w, "Will remove:")
	fmt.Fprintln(w, "  .reeve/  (all of it; git history keeps it)")
	for _, pl := range p.plugins {
		fmt.Fprintf(w, "  the %s plugin for this repo, if enabled  (%s if reeve init created it and it is left empty)\n", pl.Name, strings.Join(pl.LocalFiles, ", "))
	}
	if p.hasBlock {
		fmt.Fprintln(w, "  reeve's block in .gitignore")
	}
	if p.hasHooks {
		fmt.Fprintln(w, "  reeve's git hooks in this clone (a hook they replaced is put back)")
	}
	if len(p.branches) > 0 {
		fmt.Fprintf(w, "  reeve's keys (reeve-type, reeve-base) for %d %s in .git/config\n", len(p.branches), textx.Plural(len(p.branches), "branch", "branches"))
	}
	fmt.Fprintf(w, "  %s  (working files: reports, logs)\n", p.workDir)
	fmt.Fprintln(w, "Keeps:")
	fmt.Fprintln(w, "  your own commands")
	fmt.Fprintln(w, "  reeve itself, and each tool's plugin cache and marketplace, which other repos use")
}

// apply removes the plugins first: if a tool fails, nothing else changed.
func (p *removal) apply(root string) error {
	for _, pl := range p.plugins {
		if err := pl.Driver.Uninstall(root); err != nil {
			return err
		}
	}
	if err := removeEmptyLocals(root, localPaths(p.plugins), p.ownsLocal(root)); err != nil {
		return err
	}
	if _, err := reevesync.RemoveGitHooks(root); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(root, ".reeve")); err != nil {
		return err
	}
	deleteGitignore := p.rec.has(".gitignore") || p.rec == nil
	if err := reevesync.RemoveGitignoreBlock(root, deleteGitignore); err != nil {
		return err
	}
	for _, b := range p.branches {
		if err := state.UnsetType(root, b); err != nil {
			return err
		}
	}
	return os.RemoveAll(p.workDir)
}

// ownsLocal: reeve init created a file if its record says so or, without a
// record, the file is untracked.
func (p *removal) ownsLocal(root string) func(string) bool {
	return func(l string) bool {
		if p.rec != nil {
			return p.rec.has(l)
		}
		return !gitx.Tracked(root, l)
	}
}

func (p *removal) addCommand() string {
	if p.hasBlock {
		return "git add -A .reeve .gitignore"
	}
	return "git add -A .reeve"
}

// warnUnignoredLocals: without reeve's block the user's local files may show
// as untracked, so it says how to keep them ignored.
func warnUnignoredLocals(root string, plugins []*provider.Provider, w io.Writer) error {
	for _, p := range plugins {
		for _, f := range p.LocalFiles {
			if !fsx.Present(filepath.Join(root, f)) || gitx.Tracked(root, f) {
				continue
			}
			ignored, _, err := gitx.CheckIgnore(root, f)
			if err != nil {
				return err
			}
			if !ignored {
				fmt.Fprintf(w, "kept %s: it holds your own settings. It is no longer ignored: add %s to .gitignore, or delete the file.\n", f, f)
			}
		}
	}
	return nil
}

// emptyJSON reports whether data holds nothing but empty objects, such as
// {"enabledPlugins": {}}.
func emptyJSON(data []byte) bool {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return false
	}
	var empty func(any) bool
	empty = func(v any) bool {
		m, ok := v.(map[string]any)
		if !ok {
			return false
		}
		for _, x := range m {
			if !empty(x) {
				return false
			}
		}
		return true
	}
	return empty(v)
}
