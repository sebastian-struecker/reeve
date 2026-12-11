package flow

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/slots"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// setupRun is how one commands.setup line ended.
type setupRun struct {
	code     int
	signaled bool
	err      error
	output   string
	took     time.Duration
}

func (r setupRun) failed() bool { return r.err != nil || r.code != 0 }

// runSetup runs main's setup lines in the new worktree. A failure doesn't
// stop the rest, as a monorepo's installs are mostly independent; a signal
// (Ctrl-C) does. The full output goes to log as it comes, so a run killed
// midway, at an agent's timeout say, still leaves it.
func runSetup(wt string, lines []config.Line, log string, out io.Writer) {
	if len(lines) == 0 {
		return
	}
	var logw io.Writer = io.Discard
	if f := openLog(log, out); f != nil {
		defer f.Close()
		logw = f
	}
	failed := 0
	for i, l := range lines {
		fmt.Fprintf(out, "Setting up: %s\n", l)
		r := setupLine(wt, l, logw)
		fmt.Fprint(out, setupResult(r))
		if r.signaled {
			fmt.Fprintf(out, "Setup stopped: %d of %d line(s) didn't finish; run reeve setup in the worktree.\n", failed+len(lines)-i, len(lines))
			return
		}
		if r.failed() {
			failed++
		}
	}
	if failed > 0 {
		fmt.Fprintf(out, "Setup failed for %d of %d line(s); the session is made: once fixed, run reeve setup in the worktree.\n", failed, len(lines))
	}
}

// openLog is nil without a log.
func openLog(log string, out io.Writer) *os.File {
	if log == "" {
		return nil
	}
	f, err := os.Create(log)
	if err != nil {
		return nil
	}
	fmt.Fprintf(out, "Setup output: %s\n", log)
	return f
}

// quietWriter drops its writer's errors: a full disk mustn't fail a setup
// line over its log.
type quietWriter struct{ w io.Writer }

func (q quietWriter) Write(p []byte) (int, error) {
	_, _ = q.w.Write(p)
	return len(p), nil
}

// setupLog is the session's log path, "" when .git/reeve/ can't hold it.
func setupLog(repo, branch string) string {
	w, err := state.Open(repo)
	if err != nil || w.Ensure() != nil {
		return ""
	}
	return w.SetupLog(branch)
}

func setupLine(wt string, l config.Line, log io.Writer) setupRun {
	var buf bytes.Buffer
	log = quietWriter{log}
	fmt.Fprintf(log, "$ %s\n", l)
	w := io.MultiWriter(&buf, log)
	start := time.Now()
	code, signaled, err := slots.Step{Line: l}.Run(wt, nil, slots.Streams{Stdout: w, Stderr: w})
	return setupRun{code: code, signaled: signaled, err: err, output: buf.String(), took: time.Since(start)}
}

// setupTail is how many lines of a failed setup's output are shown.
const setupTail = 20

// setupResult is one line for a success; a failure adds the end of its output.
func setupResult(r setupRun) string {
	if !r.failed() {
		return fmt.Sprintf("  ok in %.1fs\n", r.took.Seconds())
	}
	why := fmt.Sprintf("exit %d", r.code)
	if r.err != nil {
		why = r.err.Error()
	}
	var b strings.Builder
	fmt.Fprintf(&b, "  failed (%s) after %.1fs\n", why, r.took.Seconds())
	if out := textx.Tail(r.output, setupTail); out != "" {
		for _, l := range strings.Split(out, "\n") {
			b.WriteString("  | " + l + "\n")
		}
	}
	return b.String()
}
