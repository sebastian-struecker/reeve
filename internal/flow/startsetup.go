package flow

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/slots"
)

// setupRun is how one commands.setup line ended in the new worktree.
type setupRun struct {
	line   config.Line
	code   int
	err    error
	output string // its stdout and stderr, shown only on a failure
	took   time.Duration
}

func (r setupRun) failed() bool { return r.err != nil || r.code != 0 }

// runSetup runs main's setup lines in the new worktree, each in its folder,
// and prints each result as it ends. A failure doesn't stop the rest: in a
// monorepo the lines are mostly independent installs.
func runSetup(wt string, lines []config.Line, out io.Writer) []setupRun {
	var runs []setupRun
	for _, l := range lines {
		fmt.Fprintf(out, "Setting up: %s\n", l)
		var buf bytes.Buffer
		start := time.Now()
		code, _, err := slots.Step{Slot: config.SetupSlot, Line: l}.Run(wt, nil, slots.Streams{Stdout: &buf, Stderr: &buf})
		r := setupRun{line: l, code: code, err: err, output: buf.String(), took: time.Since(start)}
		fmt.Fprint(out, setupResult(r))
		runs = append(runs, r)
	}
	if n := countFailed(runs); n > 0 {
		fmt.Fprintf(out, "Setup failed for %d of %d line(s); the session is made: once fixed, run reeve setup in the worktree.\n", n, len(runs))
	}
	return runs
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
	for _, l := range lastLines(r.output, setupTail) {
		b.WriteString("  | " + l + "\n")
	}
	return b.String()
}

func countFailed(runs []setupRun) int {
	n := 0
	for _, r := range runs {
		if r.failed() {
			n++
		}
	}
	return n
}

// lastLines are s's last n lines, none for empty output.
func lastLines(s string, n int) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	return lines[max(0, len(lines)-n):]
}
