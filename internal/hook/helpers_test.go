package hook

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

var (
	newRepo = testenv.Repo
	git     = testenv.Git
	write   = testenv.Write
)

var goodConfig = config.VersionLine() + "providers: [claude]\ntests: [\"**/*_test.go\", \"**/*.test.ts\"]\n"

var testTime = time.Date(2026, 12, 5, 14, 32, 0, 0, time.Local)

var kinds = map[string]event.Kind{
	"Read": event.Read, "Edit": event.Write, "Write": event.Write, "MultiEdit": event.Write,
	"NotebookEdit": event.Write, "Grep": event.Search, "Glob": event.Search, "Bash": event.Shell,
}

// payload builds a call in session s1; extra may set session, tool, command
// and path.
func payload(t *testing.T, ev, cwd string, extra map[string]any) *event.Call {
	t.Helper()
	c := &event.Call{Event: ev, Session: "s1", Cwd: cwd}
	for k, v := range extra {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("payload: %s is not a string", k)
		}
		switch k {
		case "session":
			c.Session = s
		case "tool":
			c.Kind = kinds[s]
		case "command":
			c.Command = s
		case "path":
			c.Path = s
		default:
			t.Fatalf("payload: unknown key %s", k)
		}
	}
	return c
}

func bashPayload(t *testing.T, cwd, command string) *event.Call {
	return payload(t, PreToolUse, cwd, map[string]any{"tool": "Bash", "command": command})
}

func filePayload(t *testing.T, cwd, tool, path string) *event.Call {
	return payload(t, PreToolUse, cwd, map[string]any{"tool": tool, "path": path})
}

// run is the hook at testTime.
func run(ev string, c *event.Call) *event.Result {
	return Run(ev, Options{Now: func() time.Time { return testTime }}, func() (*event.Call, error) { return c, nil })
}

// runUnreadable is a payload reeve can't read, with reeve running in dir.
func runUnreadable(ev, dir string) *event.Result {
	return Run(ev, Options{Dir: dir}, func() (*event.Call, error) { return nil, errors.New("hook input: not json") })
}

func denied(o *event.Result) bool {
	return o != nil && o.Deny != ""
}

func context(o *event.Result) string {
	if o == nil {
		return ""
	}
	return o.Context
}

// root is memFacts' worktree.
const root = "/repo"

// memFacts is a repo in memory: what PreToolUse decides on, and where its
// outcome goes.
type memFacts struct {
	cfg       *config.Settings
	top       string
	worktrees []string // the repo's other worktrees
	git       []string
	dirs      map[string]bool
	mainFiles []string
	testAsks  int
	approved  map[string]bool // test files the human approved deleting
	errs      []error
	sessAsk   state.SessionAsk // what waits for approval in the session
	sessWhy   string
	tickets   []state.SessionTicket
	kept      []string // the session asks whose approval was kept, by id
	waited    []string // test files added to what waits
	detached  bool     // no current branch
}

// newFacts is /repo with cfg as main's config.yaml.
func newFacts(t *testing.T, cfg string) *memFacts {
	t.Helper()
	return &memFacts{cfg: settings(t, cfg), top: root, git: []string{root + "/.git", root + "/.git"},
		dirs: map[string]bool{}}
}

// settings parses cfg as main's config.yaml; a broken one gives the defaults.
func settings(t *testing.T, cfg string) *config.Settings {
	t.Helper()
	l, _ := config.MainFiles{Config: gitx.Object{Type: "blob", Data: []byte(cfg)}}.Parse()
	if l == nil {
		t.Fatalf("no settings from %q", cfg)
	}
	return l.Settings
}

// pre answers a PreToolUse call as Run does.
func (f *memFacts) pre(in *event.Call) *event.Result {
	c := &call{in: in, f: f, at: testTime}
	o := preToolUse(c)
	if o.err != nil {
		f.errs = append(f.errs, o.err)
	}
	return c.fitProvider(PreToolUse, o.res)
}

func (f *memFacts) settings() *config.Settings { return f.cfg }
func (f *memFacts) root() string               { return f.top }
func (f *memFacts) gitDirs() []string          { return f.git }
func (f *memFacts) resolve(p string) string    { return p }
func (f *memFacts) isDir(p string) bool        { return f.dirs[p] }

func (f *memFacts) rel(p string) (string, bool) {
	if p == "" || !filepath.IsAbs(p) {
		return "", false
	}
	p = filepath.Clean(p)
	for _, r := range append([]string{f.top}, f.worktrees...) {
		if rel, ok := under(r, p); ok {
			return rel, true
		}
	}
	return "", false
}

func (f *memFacts) unapprovedDeletes(_ string, files []string) ([]string, error) {
	return slices.DeleteFunc(slices.Clone(files), func(file string) bool { return f.approved[file] }), nil
}

func (f *memFacts) branch() string {
	if f.detached {
		return ""
	}
	return "feature/x"
}

func (f *memFacts) sessionAsk(string) (state.SessionAsk, string, error) {
	return f.sessAsk, f.sessWhy, nil
}

func (f *memFacts) saveTicket(_ string, t state.SessionTicket) error {
	f.tickets = append(f.tickets, t)
	return nil
}

func (f *memFacts) loadTicket(string) (state.SessionTicket, error) {
	if len(f.tickets) == 0 {
		return state.SessionTicket{}, nil
	}
	return f.tickets[len(f.tickets)-1], nil
}

func (f *memFacts) dropTicket(string) error {
	f.tickets = nil
	return nil
}

func (f *memFacts) keepSessionApproval(_, id, _ string) (int, error) {
	if f.sessWhy != "" || id != f.sessAsk.ID {
		return 0, nil
	}
	f.kept = append(f.kept, id)
	return 1, nil
}

func (f *memFacts) waitTestDeletes(_ string, files []string) (state.SessionAsk, string, error) {
	f.waited = append(f.waited, files...)
	return f.sessAsk, f.sessWhy, nil
}

func (f *memFacts) mainTestFiles() ([]string, error) {
	f.testAsks++
	var out []string
	for _, file := range f.mainFiles {
		if f.cfg.IsTestFile(file) {
			out = append(out, file)
		}
	}
	return out, nil
}
