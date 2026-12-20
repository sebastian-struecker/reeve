// Package done is reeve done: rebase on main, the cheap stage, reviewers in parallel
// with the tests, answers and the report. Settings and reviewers come from main.
package done

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/secrets"
	"github.com/sebastian-struecker/reeve/internal/slots"
	"github.com/sebastian-struecker/reeve/internal/state"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
)

// Exit codes, shared by every reeve command.
const (
	ExitOK       = 0
	ExitFail     = 1
	ExitUsage    = 2
	ExitNeedsYou = 3 // a human has to act
)

type Options struct {
	Dir            string
	Stdout, Stderr io.Writer
	Draft          bool   // --draft: run everything, never push
	Skips          Skips  // the human-only skip flags
	Version        string // reeve's version, part of a passed step's key
	// SyncMain brings main up to the remote's main and returns the line to
	// print, or ""; ok is false when main may still be behind. nil leaves
	// main as it is, and so does a draft, which stays offline.
	SyncMain func(dir string) (line string, ok bool)
	// MainAtRemote reports whether main is the remote's main as the sync
	// just fetched it; only then do signed approvals count, since main
	// lists the approvers' keys. nil: never.
	MainAtRemote func(dir string) bool
	// ApprovalUntil is when an agent's reeve done stops waiting for reeve
	// approve, when only an approval keeps it from pushing; zero: no wait.
	ApprovalUntil time.Time
	// Agent: an agent runs this reeve done; with approvals: session it is
	// told how to ask the human in its session.
	Agent bool
	deps  deps
}

// opened is what open reads before anything runs.
type opened struct {
	root       string
	branch     string
	typ        string // the branch's reeve-type
	settings   *config.Loaded
	work       *state.WorkDir
	loadedMain string           // main when the settings were read
	synced     *Step            // bringing main up to date, when it ran
	approved   []state.Approval // what the human approved, as state.Trusted keeps it
	mainSynced bool             // main is the remote's, so signed approvals count
	release    func()           // gives back the branch's reeve done lock
}

// changes is the branch against main, read once the rebase is done.
type changes struct {
	preRebase string // the branch tip before the rebase
	mainSHA   string // main and HEAD after the rebase
	headSHA   string
	files     []gitx.FileStatus // the branch's diff against main, file by file
	asks      []ask             // changes to what the checks run, for approval
	// main's test files the branch deletes or renames away, for approval
	testDeletes []string
	testsOnMain map[string][]byte // their content on main, which an approval holds for
	// read: all of the above is read, so savePending may trust it. A run
	// that stops before the secrets scan leaves its hits out; the next run
	// finds them again.
	read bool
}

// results are what the stages found, for the verdict and the report.
type results struct {
	steps      []Step
	notes      []string          // things the report should mention
	findings   []review.Finding  // the branch's findings after this run
	answers    map[string]string // and their answers
	held       []string          // the pass line, printed by the approval step
	secretHits []secrets.Hit     // the secrets scan's hits, approved or not
	// unsyncedNoted: the note that signed approvals were left out is made
	unsyncedNoted bool
}

type run struct {
	o Options
	d deps
	opened
	changes
	results
	passes    *passCache     // the lint and test steps that passed on HEAD's tree
	main      slots.MainDirs // main's files, read once by gone
	branchCfg                // the branch's config, read once
}

// Run is reeve done: a line per step on stdout, messages on stderr.
func Run(o Options) int {
	r, err := open(o)
	if err != nil {
		fmt.Fprintf(o.Stderr, "reeve done: %v\n", err)
		return ExitFail
	}
	defer r.release()
	for _, l := range o.Skips.lines() {
		fmt.Fprintf(o.Stdout, "skip    %s\n", l)
	}
	started := r.d.now()
	code := r.pipeline()
	r.savePending()
	r.writeReport(started, code)
	return code
}

// open refuses unless this is a reeve repo, a session branch and a clean tree.
func open(o Options) (r *run, err error) {
	root, err := gitx.RepoRoot(o.Dir)
	if err != nil {
		return nil, err
	}
	f := gatherSession(root)
	if err := refuse(f); err != nil {
		return nil, err
	}
	release, err := lockBranch(root, f.branch)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			release()
		}
	}()
	d := o.deps.withDefaults()
	// Before main is read: the rules, the rebase and the review all use it.
	synced := syncStep(d, o, root)
	loadedMain, _ := gitx.RevParse(root, gitx.BranchRef(gitx.DefaultBranch))
	settings, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	work, err := state.Open(root)
	if err != nil {
		return nil, err
	}
	s := opened{root: root, branch: f.branch, typ: f.typ, settings: settings, work: work, loadedMain: loadedMain, synced: synced, release: release,
		mainSynced: mainSynced(o, root, synced)}
	r = &run{o: o, d: d, opened: s}
	if r.approved, err = r.loadApprovals(); err != nil {
		return nil, err
	}
	return r, nil
}

// mainSynced: the sync step ran, passed, and left main at the remote's main.
func mainSynced(o Options, root string, synced *Step) bool {
	return synced != nil && synced.Status != Warning && o.MainAtRemote != nil && o.MainAtRemote(root)
}

// loadApprovals reads the approvals as reeve done counts them: every read,
// at the start and while it waits, goes through state.Trusted.
func (r *run) loadApprovals() ([]state.Approval, error) {
	raw, err := r.work.LoadApprovals(r.branch)
	if err != nil {
		return nil, err
	}
	if !r.mainSynced && state.HasSigned(raw) && !r.unsyncedNoted {
		r.unsyncedNoted = true
		r.notes = append(r.notes, "signed approvals left out: main isn't known to be the remote's main (see sync main); approvals made in the terminal or the session still count")
	}
	return state.Trusted(raw, r.branch, r.settings.Signers(), r.mainSynced), nil
}

// lockBranch stops a second reeve done on the branch while this one runs.
func lockBranch(root, branch string) (release func(), err error) {
	work, err := state.Open(root)
	if err != nil {
		return nil, err
	}
	return work.LockDone(branch)
}

// syncStep brings main up to the remote's main; a main left behind it is a
// warning, since the review then sees what was merged there as the branch's.
func syncStep(d deps, o Options, root string) *Step {
	if o.SyncMain == nil || o.Draft {
		return nil
	}
	s := d.step("sync main", func(s *Step) {
		line, ok := o.SyncMain(root)
		s.Note = line
		if !ok {
			s.Status = Warning
		}
	})
	return &s
}

// sessionFacts are what refuse decides on; an error reading one is kept
// for refuse to return in its turn.
type sessionFacts struct {
	branch     string // "" when HEAD is detached
	branchErr  error  // reading the branch failed for another reason
	typ        string
	typErr     error
	hooksPath  string // core.hooksPath, when it redirects git's hooks
	unsetHooks string // how to unset it
	dirty      []gitx.Change
	dirtyErr   error
}

func gatherSession(root string) sessionFacts {
	var f sessionFacts
	branch, err := gitx.CurrentBranch(root)
	if err != nil {
		if !errors.Is(err, gitx.ErrDetached) {
			f.branchErr = err
		}
		return f
	}
	if f.branch = branch; branch == "" || branch == gitx.DefaultBranch {
		return f
	}
	f.typ, f.typErr = state.GetType(root, branch)
	if p, ok := reevesync.HooksRedirected(root); ok {
		f.hooksPath, f.unsetHooks = p, reevesync.UnsetHooksPath(root)
	}
	f.dirty, f.dirtyErr = gitx.Status(root, gitx.StatusOpts{AllUntracked: true})
	return f
}

func refuse(f sessionFacts) error {
	switch {
	case f.branchErr != nil:
		return f.branchErr
	case f.branch == "":
		return errors.New("HEAD is detached; reeve done runs on a session branch")
	case f.branch == gitx.DefaultBranch:
		return fmt.Errorf("you are on %s; reeve done runs on a session branch (reeve start <slug> --type T)", f.branch)
	case f.typErr != nil:
		return f.typErr
	case f.typ == "":
		return fmt.Errorf("branch %s is not a reeve session (no reeve-type); start one with reeve start <slug> --type T, or make this one a session with reeve start --here --type T", f.branch)
	case f.hooksPath != "":
		return fmt.Errorf("core.hooksPath is set (%s), so git skips reeve's hooks in this clone; %s, or go without them: reeve init --no-git-hooks", f.hooksPath, f.unsetHooks)
	case f.dirtyErr != nil:
		return f.dirtyErr
	case len(f.dirty) > 0:
		var b strings.Builder
		b.WriteString("the working tree has uncommitted changes; commit them first:")
		for _, c := range f.dirty {
			b.WriteString("\n  " + c.String())
		}
		return errors.New(b.String())
	}
	return nil
}

func (r *run) step(name string, f func(*Step)) Step {
	s := r.d.step(name, f)
	r.record(s)
	return s
}

func (r *run) record(steps ...Step) {
	for _, s := range steps {
		printStep(r.o.Stdout, s)
		r.steps = append(r.steps, s)
	}
}
