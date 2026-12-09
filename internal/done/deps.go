package done

import (
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
)

// deps are what done reaches for besides git and its state files: the clock,
// PATH and the branch's config. Tests fake them; a zero field is
// the real one.
type deps struct {
	now      func() time.Time
	lookPath func(string) (string, error)
	// readBranch is config.ReadBranch: it asks git for the branch.
	readBranch func(root string) (*config.Config, error)
	// mainFiles lists main's files: gitx.ListFiles at main.
	mainFiles func(root string) ([]string, error)
}

func (d deps) withDefaults() deps {
	if d.now == nil {
		d.now = time.Now
	}
	if d.lookPath == nil {
		d.lookPath = runx.LookPath
	}
	if d.readBranch == nil {
		d.readBranch = config.ReadBranch
	}
	if d.mainFiles == nil {
		d.mainFiles = func(root string) ([]string, error) {
			return gitx.ListFiles(root, gitx.BranchRef(gitx.DefaultBranch))
		}
	}
	return d
}

// step times f. f sets Status (OK when left empty), Note and Output.
func (d deps) step(name string, f func(*Step)) Step {
	s := Step{Name: name}
	start := d.now()
	f(&s)
	s.Took = d.now().Sub(start)
	if s.Status == "" {
		s.Status = OK
	}
	return s
}
