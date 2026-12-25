package done

import (
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/slots"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// ask is a change only the human may approve: one that weakens main's
// checks (an edit on the branch to a file one of main's command lines runs,
// as the branch's copy runs, or a line of main's the branch drops or
// changes; a line new on the branch asks nothing), or an edit to a file
// main protects.
type ask struct {
	Part   string // in "Needs you": "the change to Makefile"
	Detail string // what reeve approve shows
	Key    string // what an approval holds for
	// Terminal: the agent's session can't approve it, as a long change
	// doesn't fit a prompt there.
	Terminal bool
	// Signable: an approver's signature may approve it, as Detail says all
	// it holds for.
	Signable   bool
	Run        *state.RunChange // a run file's parts, for an approver to show
	Unsignable string           // why no signature approves it
}

// plainAsk is an ask whose Detail says all that an approval holds for.
func plainAsk(part, detail string) ask { return ask{Part: part, Detail: detail, Key: detail} }

// signableAsk is a plainAsk that an approver's signature may approve.
func signableAsk(part, detail string) ask {
	a := plainAsk(part, detail)
	a.Signable = true
	return a
}

func (r *run) recordAsks() {
	r.asks = append(r.runFileAsks(), r.protectedFileAsks()...)
	// Without a branch config (on main, or one that doesn't load: its step
	// fails) only the edits to what main's checks run can ask.
	if b, err := r.branchConfig(); err == nil && b != nil {
		r.asks = append(r.asks, r.branchConfigAsks(b)...)
	}
}

// askDetails lists what changed, not only its name, for the approvals: off note.
func askDetails(as []ask) string {
	var out []string
	for _, a := range as {
		out = append(out, a.Detail)
	}
	return strings.Join(out, "; ")
}

// check is one command line main runs, the folder it runs in and its step.
type check struct{ dir, command, step string }

func mainChecks(s *config.Settings) []check {
	var out []check
	for _, sl := range config.Slots {
		for _, st := range slots.Steps(s, sl) {
			out = append(out, checkOf(st))
		}
	}
	return out
}

func checkOf(st slots.Step) check {
	return check{st.Line.Dir, st.Line.Run, st.Name()}
}

// runFileAsks leaves out a line whose folder the branch removed: deleting
// a service is a change to the product, and its line no longer runs.
func (r *run) runFileAsks() []ask {
	checks := slices.DeleteFunc(mainChecks(r.settings.Settings), func(c check) bool { return r.gone(c.dir) })
	mainRef := gitx.BranchRef(gitx.DefaultBranch)
	return lineAsks(checks, refReader(r.root, mainRef), refReader(r.root, "HEAD"))
}

func (r *run) protectedFileAsks() []ask {
	mainRef := gitx.BranchRef(gitx.DefaultBranch)
	return protectedAsks(r.files, r.settings.IsProtected, refReader(r.root, mainRef), refReader(r.root, "HEAD"))
}

// refReader reads committed files at ref, once each.
func refReader(root, ref string) readAt {
	cache := map[string]*gitx.Object{}
	return func(file string) ([]byte, bool) {
		o, ok := cache[file]
		if !ok {
			objs, err := gitx.Objects(root, ref+":"+file)
			if err == nil && len(objs) == 1 && objs[0].Type == "blob" {
				o = &objs[0]
			}
			cache[file] = o
		}
		if o == nil {
			return nil, false
		}
		return o.Data, true
	}
}
