package done

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/secrets"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

type CheckOptions struct {
	Dir            string
	Quiet          bool // --quiet: failures and a count of the warnings
	Stdout, Stderr io.Writer
	deps           deps
}

// Check is reeve check, on the working tree with uncommitted changes. Drift
// is a warning only.
func Check(o CheckOptions) int {
	root, err := gitx.RepoRoot(o.Dir)
	var settings *config.Loaded
	if err == nil {
		settings, err = config.Load(root)
	}
	if err != nil {
		fmt.Fprintf(o.Stderr, "reeve check: %v\n", err)
		return ExitFail
	}
	wt, chErr := gitx.WorktreeChanges(root, gitx.BranchRef(gitx.DefaultBranch))
	r := &run{opened: opened{root: root, settings: settings}, changes: changes{files: wt}, d: o.deps.withDefaults()}
	steps := r.checkSteps(chErr)
	if o.Quiet {
		fmt.Fprint(o.Stdout, printCheckQuiet(steps))
	} else {
		fmt.Fprint(o.Stdout, printCheck(steps))
	}
	if anyFailed(steps) {
		return ExitFail
	}
	return ExitOK
}

// checkSteps are reeve check's steps, lint the only slot among them.
func (r *run) checkSteps(chErr error) []Step {
	var steps []Step
	for _, f := range r.slotSteps("lint", false, "") {
		steps = append(steps, f())
	}
	if _, err := r.branchConfig(); err != nil {
		steps = append(steps, Step{Name: "branch config", Status: Warning, Note: "doesn't load, so the lines it adds don't run", Output: err.Error()})
	}
	return append(steps,
		r.d.step("secrets scan", func(s *Step) { checkSecrets(s, r.root, r.files, chErr) }),
		r.d.step("drift", func(s *Step) {
			drift, err := reevesync.Check(r.root, r.settings)
			driftStep(s, drift, err)
		}),
	)
}

// printCheck renders each step, with the output of one that failed or warned.
func printCheck(steps []Step) string {
	var b strings.Builder
	for _, s := range steps {
		printStep(&b, s)
		if (s.Status == Failed || s.Status == Warning || s.Status == NotBlocking) && s.Output != "" {
			for _, l := range strings.Split(strings.TrimRight(s.Output, "\n"), "\n") {
				fmt.Fprintf(&b, "  %s\n", l)
			}
		}
	}
	return b.String()
}

// printCheckQuiet is what a commit shows: the failed steps with their
// output, and one line that counts the steps that only warned.
func printCheckQuiet(steps []Step) string {
	var b strings.Builder
	var warned []string
	for _, s := range steps {
		switch {
		case s.Status == Failed:
			b.WriteString(printCheck([]Step{s}))
		case s.Status == Warning || s.Status == NotBlocking:
			warned = append(warned, withNote(s.Name, s.Note))
		}
	}
	if len(warned) > 0 {
		fmt.Fprintf(&b, "reeve check: %d %s warned (%s); run reeve check to see %s\n",
			len(warned), textx.Plural(len(warned), "step", "steps"), strings.Join(warned, "; "), textx.Plural(len(warned), "it", "them"))
	}
	return b.String()
}

func withNote(name, note string) string {
	if note == "" {
		return name
	}
	return name + ": " + note
}

// checkSecrets scans the lines the index and the working tree add against
// main, in every file they add or change, so a leak shows before the commit
// whichever copy holds it. An untracked file is read whole.
func checkSecrets(s *Step, root string, changes []gitx.FileStatus, chErr error) {
	if chErr != nil {
		s.Status, s.Note = Failed, chErr.Error()
		return
	}
	untracked, err := gitx.UntrackedFiles(root)
	var staged []gitx.FileStatus
	if err == nil {
		staged, err = gitx.StagedFiles(root, gitx.BranchRef(gitx.DefaultBranch))
	}
	var files []scanFile
	if err == nil {
		files, err = worktreeScanFiles(root, unionPaths(addedOrChanged(changes), addedOrChanged(staged)))
	}
	if err != nil {
		s.Status, s.Note = Failed, err.Error()
		return
	}
	text, unscanned := sortScan(files)
	hits, err := worktreeHits(root, text, untracked)
	if err != nil {
		s.Status, s.Note = Failed, err.Error()
		return
	}
	s.Status, s.Note, s.Output = secretsVerdict(len(text), unscanned, hits, 0)
	if len(hits) > 0 {
		s.Output += "\n" + checkSecretsAdvice
	}
}

const checkSecretsAdvice = "Redact them before you commit. If one is a false positive, stop and ask the human."

// unionPaths is a, then the paths of b it lacks.
func unionPaths(a, b []string) []string {
	out := slices.Clone(a)
	for _, p := range b {
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// worktreeHits scans the tracked files' added lines and the untracked files whole.
func worktreeHits(root string, text []scanFile, untracked []string) ([]secrets.Hit, error) {
	isNew := map[string]bool{}
	for _, p := range untracked {
		isNew[p] = true
	}
	var tracked []string
	var hits []secrets.Hit
	for _, f := range text {
		if !isNew[f.path] {
			tracked = append(tracked, f.path)
			continue
		}
		h, err := secrets.ScanText(f.path, f.data)
		if err != nil {
			return nil, err
		}
		hits = append(hits, h...)
	}
	if len(tracked) == 0 {
		return hits, nil
	}
	h, err := stagedAndWorktreeHits(root, tracked)
	return append(hits, h...), err
}

// stagedAndWorktreeHits scans what the index and the working tree add, each hit once.
func stagedAndWorktreeHits(root string, tracked []string) ([]secrets.Hit, error) {
	base := gitx.BranchRef(gitx.DefaultBranch)
	var hits []secrets.Hit
	for _, diffOf := range []func(string, string, int, ...string) ([]byte, error){gitx.IndexTextDiff, gitx.WorktreeTextDiff} {
		diff, err := diffOf(root, base, 0, tracked...)
		if err != nil {
			return nil, err
		}
		h, err := secrets.ScanDiff(diff)
		if err != nil {
			return nil, err
		}
		for _, x := range h {
			if !slices.Contains(hits, x) {
				hits = append(hits, x)
			}
		}
	}
	return hits, nil
}

// worktreeScanFiles reads the files from the working tree; one deleted
// there is left out.
func worktreeScanFiles(root string, paths []string) ([]scanFile, error) {
	var files []scanFile
	for _, rel := range paths {
		p := filepath.Join(root, filepath.FromSlash(rel))
		fi, err := os.Lstat(p)
		switch {
		case errors.Is(err, os.ErrNotExist):
			continue
		case err != nil:
			return nil, err
		case !fi.Mode().IsRegular():
			files = append(files, scanFile{path: rel, size: -1})
			continue
		}
		f := scanFile{path: rel, size: fi.Size()}
		if f.size <= secrets.MaxSize {
			if f.data, err = os.ReadFile(p); err != nil {
				return nil, err
			}
		}
		files = append(files, f)
	}
	return files, nil
}

// driftStep never fails the check.
func driftStep(s *Step, drift []reevesync.Drift, err error) {
	var lines []string
	for _, d := range drift {
		lines = append(lines, d.String())
	}
	if err != nil {
		lines = append(lines, "drift check incomplete: "+err.Error())
	}
	if len(lines) == 0 {
		s.Note = "none"
		return
	}
	s.Status, s.Note, s.Output = Warning, fmt.Sprintf("setup: %d to fix", len(lines)), strings.Join(lines, "\n")
}
