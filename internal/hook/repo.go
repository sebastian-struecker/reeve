package hook

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// facts is what PreToolUse decides on. *Repo reads it from git and the caches
// in .git/reeve/; tests keep it in memory. A decision asks for the costly ones
// (git) only when a call needs them.
type facts interface {
	settings() *config.Settings
	root() string
	gitDirs() []string             // the common git folder and the worktree's own
	rel(abs string) (string, bool) // slash path relative to its worktree's root
	resolve(p string) string       // symlinks resolved, also for a path not there yet
	isDir(p string) bool
	mainTestFiles() ([]string, error) // main's test files
	// unapprovedDeletes: the files whose deletion, as main has them, the
	// human hasn't approved on branch with reeve approve --test-delete.
	unapprovedDeletes(branch string, files []string) ([]string, error)
	branch() string // the current branch, "" when detached or unknown
	// sessionAsk is what the agent may ask the human to approve in the
	// session on branch, or why there is nothing (state.DecideSessionAsk).
	sessionAsk(branch string) (state.SessionAsk, string, error)
	saveTicket(branch string, t state.SessionTicket) error
	loadTicket(branch string) (state.SessionTicket, error)
	dropTicket(branch string) error
	// keepSessionApproval approves what waits, if it is still the session
	// ask with id; n is how many items.
	keepSessionApproval(branch, id, when string) (n int, err error)
	// waitTestDeletes adds deleting files to what waits on branch, so the
	// agent may ask for it in the session, and returns that ask or why
	// there is none.
	waitTestDeletes(branch string, files []string) (state.SessionAsk, string, error)
}

// errNotReeve means main has no .reeve/config.yaml.
var errNotReeve = errors.New("not a reeve repo")

type Repo struct {
	Dir       string           // the payload's cwd
	Settings  *config.Settings // never nil; the defaults when ConfigErr is set
	ConfigErr error            // config.yaml on main can't be read
	MainSHA   string           // main's commit when known without git, else ""
	ReadErr   error            // main's files couldn't be read at all (git failed)

	dirs *gitx.Dirs
}

// Bump mainCacheKey when the cached form of main's files changes.
const mainCacheKey = "v2"

// OpenRepo caches main's .reeve/ files in .git/reeve/ under main's commit, read from
// the ref files: the hook runs on every tool call, and a git process costs
// about as much as reeve itself.
func OpenRepo(dir string) (*Repo, error) {
	dirs, err := gitx.FindDirs(dir)
	if err != nil {
		return nil, err
	}
	r := &Repo{Dir: dir, dirs: dirs}
	files, err := r.readMainFiles()
	if err != nil {
		return r.unreadMain(err)
	}
	if files.Config.Type == "" {
		return nil, errNotReeve
	}
	l, err := files.Parse()
	if l == nil {
		return nil, err
	}
	r.Settings, r.ConfigErr = l.Settings, err
	return r, nil
}

// unreadMain: .git/reeve/ exists only in reeve repos. There, a read failure keeps
// the built-in guards on and is logged; elsewhere reeve stays out.
func (r *Repo) unreadMain(err error) (*Repo, error) {
	if r.MainSHA == "" || !fsx.IsDir(r.WorkDir().Dir) {
		return nil, err
	}
	settings, derr := config.Defaults()
	if derr != nil {
		return nil, derr
	}
	r.Settings, r.ReadErr = settings, err
	r.ConfigErr = fmt.Errorf("can't read .reeve/ on %s: %w", gitx.DefaultBranch, err)
	return r, nil
}

// readMainFiles caches only when config.yaml exists.
func (r *Repo) readMainFiles() (config.MainFiles, error) {
	if sha, known := gitx.BranchCommit(r.dirs.Common, gitx.DefaultBranch); known {
		r.MainSHA = sha
	}
	m := r.main()
	at := m.Ref()
	return state.FromMain(m, "main-settings.json", mainCacheKey, func() (config.MainFiles, bool, error) {
		f, err := config.ReadMain(m.Dir, at)
		return f, f.Config.Type != "", err
	})
}

// main reads through the caches in .git/reeve/, keyed by main's commit when known without git.
func (r *Repo) main() state.Main {
	return state.Main{Work: r.WorkDir(), Dir: r.Dir, SHA: r.MainSHA}
}

// WorkDir is the repo's .git/reeve/, which may not exist yet.
func (r *Repo) WorkDir() *state.WorkDir {
	return &state.WorkDir{Dir: filepath.Join(r.dirs.Common, "reeve")}
}

// Root is the top of the worktree the hook runs in, symlinks resolved.
func (r *Repo) Root() string { return r.dirs.Root }

// The markers of the warnings given once per session.
const (
	configMarker = "config-warned"
	formatMarker = "format-warned"
)

// firstWarning reports whether the session is unwarned about what name
// marks, and marks it warned.
func firstWarning(r *Repo, name, session string) bool {
	if warned(r, name, session) {
		return false
	}
	if w := r.WorkDir(); w.Ensure() == nil {
		state.AppendLine(filepath.Join(w.Dir, name), r.MainSHA+" "+session, maxLogSize)
	}
	return true
}

// warned: one line per warned session, so concurrent sessions don't reset
// each other; keyed by main's commit too, so a new config on main warns
// again. A session without an id is never taken as warned.
func warned(r *Repo, name, session string) bool {
	b, err := os.ReadFile(filepath.Join(r.WorkDir().Dir, name))
	if err != nil || session == "" {
		return false
	}
	key := r.MainSHA + " " + session
	for _, line := range strings.Split(string(b), "\n") {
		if line == key {
			return true
		}
	}
	return false
}

// logError is the only trace of an internal error: the hook never blocks because of one.
func (r *Repo) logError(event string, err error, at time.Time) {
	w := r.WorkDir()
	if w.Ensure() != nil {
		return
	}
	msg := strings.ReplaceAll(err.Error(), "\n", " ")
	state.AppendLine(filepath.Join(w.Dir, "hook-errors.log"), fmt.Sprintf("%s %s: %s", at.Format(time.RFC3339), event, msg), maxLogSize)
}

// maxLogSize caps the hook's own appended files: its error log and the warning markers.
const maxLogSize = 256 << 10

func (r *Repo) settings() *config.Settings { return r.Settings }
func (r *Repo) root() string               { return r.dirs.Root }
func (r *Repo) gitDirs() []string          { return []string{r.dirs.Common, r.dirs.GitDir} }
func (r *Repo) resolve(p string) string    { return resolve(p) }
func (r *Repo) isDir(p string) bool        { return fsx.IsDir(p) }
