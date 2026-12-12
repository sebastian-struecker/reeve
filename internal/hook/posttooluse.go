package hook

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/runx"
)

// A format check that runs longer is stopped and logged, not reported to the
// agent; the user hears of it once, and the session skips it from then on.
const defaultFormatTimeout = 5 * time.Second

var errStopped = errors.New("stopped")

const maxFormatOutput = 2000

// postToolUse keeps an approval given in the session, after the command the
// human allowed, and runs commands.format_check on the edited file, speaking
// only when it fails; the edit already happened, so its block only adds the
// reason.
func postToolUse(c *call, r *Repo) outcome {
	if c.in.Kind == event.Shell {
		return sessionPost(c)
	}
	if c.in.Kind != event.Write {
		return outcome{}
	}
	p, rel, ok := c.toolFile()
	if !ok || warned(r, formatMarker, c.sessionKey()) {
		return outcome{}
	}
	msg, err := r.formatCheck(p, c.formatTimeout)
	o := formatOutcome(rel, msg, err)
	if errors.Is(err, errStopped) && firstWarning(r, formatMarker, c.sessionKey()) {
		o.res = &event.Result{Message: slowFormat(c.formatTimeout)}
	}
	return o
}

// slowFormat tells the user, since the agent can't change main's config.
func slowFormat(limit time.Duration) string {
	return fmt.Sprintf("reeve: commands.format_check ran past %v and was stopped, so this session's edits are no longer format-checked; reeve done's lint still runs. Point it at a quicker command on main, such as the formatter's own binary rather than a launcher like npx.", limit)
}

// formatOutcome answers the edit; problem is the failed format check, or "".
func formatOutcome(rel, problem string, err error) outcome {
	if problem == "" {
		return outcome{err: err}
	}
	reason := fmt.Sprintf("reeve: the format check on %s failed. Fix this now:\n%s", rel, problem)
	return outcome{res: &event.Result{Block: reason}, err: err}
}

func (r *Repo) formatCheck(p string, limit time.Duration) (string, error) {
	line := r.Settings.Commands.FormatCheck
	if strings.TrimSpace(line) == "" {
		return "", nil
	}
	cmd := strings.ReplaceAll(line, "{file}", runx.ShellQuote(p))
	var out bytes.Buffer
	code, _, err := runx.ShellEnv(r.Root(), cmd, nil, limit, runx.Streams{Stdout: &out, Stderr: &out})
	return formatResult(cmd, limit, code, out.String(), err)
}

// formatResult is the problem to report, or the error to log: a check that
// can't run or runs too long is reeve's problem, not the agent's.
func formatResult(cmd string, limit time.Duration, code int, out string, err error) (string, error) {
	switch {
	case errors.Is(err, runx.ErrTimeout):
		return "", fmt.Errorf("commands.format_check ran past %v and was %w: %s", limit, errStopped, cmd)
	case err != nil:
		return "", fmt.Errorf("commands.format_check: %w", err)
	case code == 0:
		return "", nil
	}
	text := strings.TrimSpace(out)
	if len(text) > maxFormatOutput {
		text = text[:maxFormatOutput] + " …"
	}
	return fmt.Sprintf("commands.format_check failed (exit %d): %s\n%s", code, cmd, text), nil
}
