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

// A format check that runs longer is killed and logged, not reported to the agent.
const formatTimeout = time.Second

const maxFormatOutput = 2000

// postToolUse runs commands.format_check on the edited file, and speaks only
// when it fails; the edit already happened, so its block only adds the reason.
func postToolUse(c *call, r *Repo) outcome {
	if c.in.Kind != event.Write {
		return outcome{}
	}
	p, rel, ok := c.toolFile()
	if !ok {
		return outcome{}
	}
	msg, err := r.formatCheck(p)
	return formatOutcome(rel, msg, err)
}

// formatOutcome answers the edit; problem is the failed format check, or "".
func formatOutcome(rel, problem string, err error) outcome {
	if problem == "" {
		return outcome{err: err}
	}
	reason := fmt.Sprintf("reeve: the format check on %s failed. Fix this now:\n%s", rel, problem)
	return outcome{res: &event.Result{Block: reason}, err: err}
}

func (r *Repo) formatCheck(p string) (string, error) {
	line := r.Settings.Commands.FormatCheck
	if strings.TrimSpace(line) == "" {
		return "", nil
	}
	cmd := strings.ReplaceAll(line, "{file}", runx.ShellQuote(p))
	var out bytes.Buffer
	code, _, err := runx.ShellEnv(r.Root(), cmd, nil, formatTimeout, runx.Streams{Stdout: &out, Stderr: &out})
	return formatResult(cmd, code, out.String(), err)
}

// formatResult is the problem to report, or the error to log: a check that
// can't run or runs too long is reeve's problem, not the agent's.
func formatResult(cmd string, code int, out string, err error) (string, error) {
	switch {
	case errors.Is(err, runx.ErrTimeout):
		return "", fmt.Errorf("commands.format_check ran past %v and was stopped: %s", formatTimeout, cmd)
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
