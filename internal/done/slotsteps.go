package done

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/slots"
)

// slotSteps runs slot's steps one after another. A slot with no step gives one
// skipped step, so the output says so.
func (r *run) slotSteps(slot string, skip bool, flag string) []func() Step {
	fs := r.slotStepList(slot, skip, flag)
	if len(fs) == 0 {
		fs = []func() Step{r.noStep(slot, skip, flag)}
	}
	return inOrder(fs)
}

// lintAndAuditSteps adds nothing for no audit step: an audit is never required.
func (r *run) lintAndAuditSteps(skip bool, flag string) []func() Step {
	fs := r.slotStepList("lint", skip, flag)
	if len(fs) == 0 {
		fs = []func() Step{r.noStep("lint", skip, flag)}
	}
	return inOrder(append(fs, r.slotStepList("audit", skip, flag)...))
}

func (r *run) noStep(slot string, skip bool, flag string) func() Step {
	none := Step{Name: slot, Status: Skipped, Note: "commands." + slot + " not set"}
	if skip {
		none = skipped(none.Name, flag)
	}
	return func() Step { return none }
}

func (r *run) slotStepList(slot string, skip bool, flag string) []func() Step {
	// A branch config that doesn't load adds no lines; the branch config step says so.
	b, _ := r.branchConfig()
	in := slots.PlanInput{Settings: r.settings.Settings, Branch: b, Gone: r.gone, Changed: slots.ChangedPaths(r.files)}
	var fs []func() Step
	for _, st := range slots.Plan(in, slot) {
		name := st.Name()
		switch dir := st.Line.Dir; {
		case skip:
			fs = append(fs, func() Step { return skipped(name, flag) })
		case st.Added: // the branch's own line: a folder it lacks is a mistake, so it runs and fails
			fs = append(fs, withAddedNote(r.cachedStep(name, st)))
		case r.gone(dir):
			gone := Step{Name: name, Status: Skipped, Note: dir + "/ is gone on this branch"}
			fs = append(fs, func() Step { return gone })
		default:
			fs = append(fs, r.cachedStep(name, st))
		}
	}
	return fs
}

// withAddedNote marks a line main doesn't have, so the output says where it came from.
func withAddedNote(f func() Step) func() Step {
	return func() Step {
		s := f()
		s.Note = strings.TrimSuffix(addedNote+"; "+s.Note, "; ")
		return s
	}
}

const addedNote = "added on this branch"

// branchCfg is the branch's own config.yaml, read once: the steps, asks
// and report all compare it with main's.
type branchCfg struct {
	once sync.Once
	cfg  *config.Config
	err  error
}

// branchConfig is nil without a branch config, and with one that doesn't load
// (err says why).
func (r *run) branchConfig() (*config.Config, error) {
	r.branchCfg.once.Do(func() { r.branchCfg.cfg, r.branchCfg.err = r.d.readBranch(r.root) })
	return r.branchCfg.cfg, r.branchCfg.err
}

// gone: the branch removed the folder a line of main's runs in. That line
// can't run, and dropping it doesn't hold back the lines the branch adds. A
// folder main doesn't have either (a typo in dir:) isn't gone: its step
// runs and fails.
func (r *run) gone(dir string) bool {
	if dir == "" {
		return false
	}
	if fi, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(dir))); err == nil && fi.IsDir() {
		return false
	}
	return r.main.hasDir(r.root, r.d.mainFiles, dir)
}

// mainTree lists main's files once, for the steps that run in parallel.
type mainTree struct {
	once  sync.Once
	files []string
}

// hasDir: main has a file under dir. A failed listing says no, so the
// line runs.
func (m *mainTree) hasDir(root string, list func(string) ([]string, error), dir string) bool {
	m.once.Do(func() { m.files, _ = list(root) })
	return slices.ContainsFunc(m.files, func(f string) bool { return strings.HasPrefix(f, dir+"/") })
}

func (r *run) slotStep(st slots.Step) func(*Step) {
	return func(s *Step) {
		var out bytes.Buffer
		code, signaled, err := st.Run(r.root, nil, runx.Streams{Stdout: &out, Stderr: &out})
		s.Output = out.String()
		s.finish(code, signaled, err)
		if st.NotBlocking && err == nil && !signaled {
			s.MayFail = true
			if s.Status == Failed {
				s.Status = NotBlocking
			}
		}
	}
}

// inOrder makes each of fs wait for the one before it when parallel starts them together.
func inOrder(fs []func() Step) []func() Step {
	out := make([]func() Step, len(fs))
	var prev chan struct{}
	for i, f := range fs {
		wait, done := prev, make(chan struct{})
		out[i] = func() Step {
			if wait != nil {
				<-wait
			}
			defer close(done)
			return f()
		}
		prev = done
	}
	return out
}
