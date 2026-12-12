package hook

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/provider"
)

// MaxInput bounds what reeve reads from stdin; payloads are small, but a Write
// carries the whole file.
const MaxInput = 64 << 20

const (
	PreToolUse   = event.PreToolUse
	PostToolUse  = event.PostToolUse
	SessionStart = event.SessionStart
)

// Options is what the caller learns from the machine: the hook reads no
// environment of its own.
type Options struct {
	Dir      string           // reeve's own working folder, for a payload without a cwd
	Reviewer bool             // REEVE_REVIEWER=1: one of reeve's own reviewers runs this
	Now      func() time.Time // nil means time.Now
	// FormatTimeout stops commands.format_check; 0 means defaultFormatTimeout.
	FormatTimeout time.Duration
}

func (o Options) now() time.Time {
	if o.Now == nil {
		return time.Now()
	}
	return o.Now()
}

func (o Options) formatTimeout() time.Duration {
	return cmp.Or(o.FormatTimeout, defaultFormatTimeout)
}

type call struct {
	in            *event.Call
	f             facts
	at            time.Time // when the hook started
	formatTimeout time.Duration
}

// A handler gathers what its event needs from the repo and decides; Run
// applies the outcome.
type handler func(c *call, r *Repo) outcome

var handlers = map[string]handler{
	PreToolUse:   func(c *call, _ *Repo) outcome { return preToolUse(c) },
	PostToolUse:  postToolUse,
	SessionStart: sessionStart,
}

// Run is `reeve hook <name>`. It never fails, so a reeve bug never blocks a tool
// call, except one that stops the guards checking it in a reeve repo; it stays
// silent outside reeve repos and for reeve's own reviewers. An unreadable
// config on main warns once per session.
func Run(name string, o Options, read func() (*event.Call, error)) (res *event.Result) {
	defer func() {
		if recover() != nil {
			res = nil
		}
	}()
	h, ok := handlers[name]
	if o.Reviewer || !ok {
		return nil
	}
	at := o.now()
	in, err := read()
	if err != nil {
		return unreadable(name, o.Dir, err, at)
	}
	if in.Cwd == "" {
		in.Cwd = o.Dir
	}
	if in.Cwd == "" {
		return nil
	}
	repo, err := OpenRepo(in.Cwd)
	if err != nil { // not a reeve repo, or git failed outside one: stay out of the way
		return nil
	}
	c := &call{in: in, f: repo, at: at, formatTimeout: o.formatTimeout()}
	return c.answer(name, repo, h)
}

// unreadable: without a payload there is no cwd, so reeve logs only if its own
// folder is a reeve repo. There, a tool call reeve can't read (too big, cut short,
// malformed) could be anything, so it is denied.
func unreadable(name, dir string, err error, at time.Time) *event.Result {
	if dir == "" {
		return nil
	}
	repo, rerr := OpenRepo(dir)
	if rerr != nil {
		return nil
	}
	repo.logError(name, err, at)
	if name == PreToolUse {
		return deny("reeve: couldn't read this tool call, so the guards can't check it. Make it smaller or simpler and retry." + reportAndStop)
	}
	return nil
}

func (c *call) answer(name string, r *Repo, h handler) *event.Result {
	if r.ReadErr != nil {
		r.logError(name, r.ReadErr, c.at)
	}
	o := c.handle(name, r, h)
	if o.err != nil {
		r.logError(name, o.err, c.at)
	}
	out := c.fitProvider(name, o.res)
	if r.ConfigErr == nil || !firstWarning(r, configMarker, c.sessionKey()) {
		return out
	}
	if out == nil {
		out = &event.Result{}
	}
	out.Message = strings.TrimSpace(configWarning(r.ConfigErr) + "\n" + out.Message)
	return out
}

// handle runs h. A panic is logged, and denies a tool call it stopped the
// guards checking, as an unreadable call is denied: it could be anything.
func (c *call) handle(name string, r *Repo, h handler) (o outcome) {
	defer func() {
		if p := recover(); p != nil {
			o = outcome{err: fmt.Errorf("panic: %v", p)}
			if name == PreToolUse {
				o.res = deny("reeve: an internal error kept the guards from checking this tool call. Retry it in a simpler form." + reportAndStop)
			}
		}
	}()
	return h(c, r)
}

func configWarning(err error) string {
	return fmt.Sprintf("reeve: %v. The built-in guards stay on (git push, --no-verify, human-only flags); fix the file on main.", err)
}

// outcome is a handler's answer and an error to log.
type outcome struct {
	res *event.Result
	err error // logged; never blocks
}

// A call that names no provider (such as in tests) is the bare_hook provider's.
func (c *call) provider() *provider.Provider {
	if c.in.Provider == "" {
		p, _ := provider.Bare()
		return p
	}
	p, _ := provider.Get(c.in.Provider)
	return p
}

// sessionKey includes the provider: two tools may use the same session IDs.
func (c *call) sessionKey() string {
	if c.in.Provider == "" {
		return c.in.Session
	}
	return c.in.Provider + "/" + c.in.Session
}

// fitProvider turns a block into a report for a provider that can't stop a
// tool call before it runs.
func (c *call) fitProvider(name string, out *event.Result) *event.Result {
	p := c.provider()
	if out == nil || out.Deny == "" || name != PreToolUse || p == nil || p.BlocksBefore {
		return out
	}
	note := "reeve would have blocked this call, but " + p.Name + " runs it anyway; undo what it did if the reason below says it shouldn't have run.\n\n" + out.Deny
	return &event.Result{Context: note, Message: out.Message}
}

func deny(reason string) *event.Result { return &event.Result{Deny: reason} }

func addContext(text string) *event.Result { return &event.Result{Context: text} }

// preToolUse runs the guards; the first block wins.
func preToolUse(c *call) outcome {
	var cmds []Cmd
	if c.in.Kind == event.Shell {
		cmds = effective(ParseCommands(c.in.Command))
		if o, ok := sessionApproval(c, cmds); ok {
			return o
		}
		if reason := commandGuards(c, cmds); reason != "" {
			return outcome{res: deny(reason)}
		}
	}
	if rel, ok := c.gitDirWrites(cmds); ok {
		return outcome{res: deny(reasonGitDir(rel))}
	}
	reason, err := testGuard(c, cmds)
	if reason != "" {
		return outcome{res: deny(reason), err: err}
	}
	return outcome{err: err}
}
