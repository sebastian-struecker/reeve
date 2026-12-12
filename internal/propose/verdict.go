package propose

import "fmt"

// A line's status.
const (
	StatusOK     = "ok"
	StatusFailed = "failed"
)

// Verdict is one line and how its run went.
type Verdict struct {
	Slot   string `json:"slot"`
	Dir    string `json:"dir,omitempty"`
	Run    string `json:"run"`
	Status string `json:"status"`
	Why    string `json:"why,omitempty"`
	Output string `json:"output,omitempty"` // the end of a failed line's output
}

// outcome is what one run of a line gave.
type outcome struct {
	code       int
	err        error // it didn't start, or timed out
	output     string
	dirtied    bool // it changed the worktree's tracked or unignored files
	timedOut   bool
	signaled   bool // killed, or reeve was interrupted: the run stops
	missingDir bool
}

// The shell's codes for a command it couldn't run.
const (
	notExecutable = 126
	notFound      = 127
)

// verdictAfterRun: a line passes when it exits 0, and a lint line only when
// it also leaves the tree as it was. An audit that finds something still
// passes: its advisories change outside the repo, and reeve done blocks on
// one only when a branch changes a dependency file. One that can't run
// doesn't.
func verdictAfterRun(v Verdict, o outcome) Verdict {
	switch {
	case o.missingDir:
		v.Status, v.Why = StatusFailed, fmt.Sprintf("dir %s is not in the last commit", v.Dir)
	case o.signaled && !o.timedOut:
		v.Status, v.Why, v.Output = StatusFailed, "interrupted", o.output
	case o.timedOut:
		v.Status, v.Why, v.Output = StatusFailed, "timed out", o.output
	case o.err != nil:
		v.Status, v.Why = StatusFailed, o.err.Error()
	case o.code == notExecutable || o.code == notFound:
		v.Status, v.Why, v.Output = StatusFailed, fmt.Sprintf("exit %d: the command couldn't run", o.code), o.output
	case o.code != 0 && v.Slot != "audit":
		v.Status, v.Why, v.Output = StatusFailed, fmt.Sprintf("exit %d", o.code), o.output
	case v.Slot == "lint" && o.dirtied:
		v.Status, v.Why = StatusFailed, "it changed the tree: a lint line must only check (no --fix or --write)"
	default:
		v.Status = StatusOK
	}
	return v
}
