package done

import (
	"fmt"
	"io"
	"sync"
	"time"
)

type Status string

const (
	OK      Status = "ok"
	Failed  Status = "failed"
	Skipped Status = "skipped"
	// Warning is a finding that never fails the run: drift.
	Warning Status = "warning"
	// NotBlocking is a failed audit on a branch that changed no dependency file.
	NotBlocking Status = "not blocking"
	// Wait is a step that passes only once a human approves.
	Wait Status = "wait"
)

type Step struct {
	Name   string
	Status Status
	Note   string        // one line: why it failed or was skipped
	Output string        // the command's output, kept for a failure
	Took   time.Duration // wall-clock time
	// MayFail: an audit that ran and whose failure doesn't block, for the
	// report.
	MayFail bool
}

// finish marks the step failed, with a note, unless its command passed.
func (s *Step) finish(code int, signaled bool, err error) {
	switch {
	case err != nil:
		s.Status, s.Note = Failed, err.Error()
	case signaled:
		s.Status, s.Note = Failed, "interrupted"
	case code != 0:
		s.Status, s.Note = Failed, fmt.Sprintf("exit %d", code)
	}
}

// parallel returns the results in the order given.
func parallel(fs ...func() Step) []Step {
	out := make([]Step, len(fs))
	var wg sync.WaitGroup
	for i, f := range fs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = f()
		}()
	}
	wg.Wait()
	return out
}

func printStep(w io.Writer, s Step) {
	status := string(s.Status)
	if len(status) >= 8 {
		status += " "
	}
	line := fmt.Sprintf("%-8s%-24s%5.1fs", status, s.Name, s.Took.Seconds())
	if s.Note != "" {
		line += "  " + s.Note
	}
	fmt.Fprintln(w, line)
}

func anyFailed(steps []Step) bool {
	for _, s := range steps {
		if s.Status == Failed {
			return true
		}
	}
	return false
}

func stepsWith(steps []Step, st Status) []string {
	var names []string
	for _, s := range steps {
		if s.Status == st {
			names = append(names, s.Name)
		}
	}
	return names
}
