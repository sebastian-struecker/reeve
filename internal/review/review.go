// Package review runs reeve done's reviewers: each reviewer's `run` line gets
// the brief on stdin, and their findings are parsed and merged.
package review

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/runx"
)

// Finding: the builder answers each.
type Finding struct {
	ID       string `json:"id"`
	Reviewer string `json:"reviewer"` // the reviewer's id
	Severity string `json:"severity"` // high, medium or low: ranks the findings
	Kind     string `json:"kind"`     // short kebab slug
	File     string `json:"file"`
	Line     int    `json:"line,omitempty"`
	Title    string `json:"title"`
	Detail   string `json:"detail,omitempty"`
	// Again is the id of the earlier finding this one raises again, from
	// the reviewer's output; storing the merged finding drops it.
	Again string `json:"-"`
	// Rejected is the builder's answer the reviewer last raised it against.
	Rejected string `json:"rejected,omitempty"`
}

// NewID hashes reviewer, file and title, so a finding keeps its id across runs.
func NewID(reviewer, file, title string) string {
	sum := sha256.Sum256([]byte(reviewer + "\x00" + file + "\x00" + title))
	return hex.EncodeToString(sum[:4])
}

// Env silences reeve hook in a reviewer, so a plugin it loads doesn't interfere.
var Env = []string{"REEVE_REVIEWER=1"}

const Timeout = 10 * time.Minute

const TimeoutKind = "reviewer-timeout"

// Unusable reports whether f stands for a review that didn't happen rather
// than a problem in the code.
func Unusable(f Finding) bool { return f.Kind == UnreadableKind || f.Kind == TimeoutKind }

// Run kills a reviewer past Timeout and gives a TimeoutKind finding; a
// non-zero exit is an error carrying the end of stderr. An answer reeve
// can't read is asked for once more.
func Run(dir string, rv config.Reviewer, brief string) ([]Finding, error) {
	return run(dir, rv, brief, Timeout)
}

func run(dir string, rv config.Reviewer, brief string, timeout time.Duration) ([]Finding, error) {
	start := time.Now()
	fs, err := runOnce(dir, rv, brief, timeout, timeout)
	if err != nil {
		return fs, err
	}
	if limit, ok := retry(fs, time.Since(start), timeout); ok {
		return runOnce(dir, rv, brief, limit, timeout)
	}
	return fs, nil
}

// retry: a malformed answer is most often a slip in the JSON, not the
// review, so it is asked for once more, within what is left of timeout. A
// first run that took more than half of it leaves too little: its answer
// stands, since an agent's command limit is about as long as timeout.
func retry(fs []Finding, took, timeout time.Duration) (time.Duration, bool) {
	if len(fs) != 1 || fs[0].Kind != UnreadableKind || took > timeout/2 {
		return 0, false
	}
	return timeout - took, true
}

// runOnce stops the reviewer at limit, but a timeout finding names the whole
// timeout: its title makes its id, which must stay the same across runs.
func runOnce(dir string, rv config.Reviewer, brief string, limit, timeout time.Duration) ([]Finding, error) {
	var out, errb bytes.Buffer
	code, signaled, err := runx.ShellEnv(dir, rv.Run, Env, limit, runx.Streams{Stdin: strings.NewReader(brief), Stdout: &out, Stderr: &errb})
	return outcome(rv.ID, exit{code, signaled, err}, timeout, out.String(), errb.String())
}

type exit struct {
	code     int
	signaled bool
	err      error
}

func outcome(reviewer string, x exit, timeout time.Duration, stdout, stderr string) ([]Finding, error) {
	switch {
	case errors.Is(x.err, runx.ErrTimeout):
		title := fmt.Sprintf("reviewer timed out after %s", timeout)
		return []Finding{{
			ID: NewID(reviewer, "", title), Reviewer: reviewer, Severity: "medium", Kind: TimeoutKind, Title: title,
			Detail: "The reviewer was stopped, so this change wasn't reviewed; the next reeve done reviews it again.",
		}}, nil
	case x.err != nil:
		return nil, x.err
	case x.signaled:
		return nil, fmt.Errorf("reviewer %s was interrupted", reviewer)
	case x.code != 0:
		msg := strings.TrimSpace(stderr)
		if len(msg) > 2000 {
			msg = "…" + msg[len(msg)-2000:]
		}
		return nil, fmt.Errorf("reviewer %s failed (exit %d): %s", reviewer, x.code, msg)
	}
	return Parse(reviewer, stdout), nil
}

// severityRank puts unknown last.
func severityRank(s string) int {
	switch s {
	case "high":
		return 0
	case "medium":
		return 1
	case "low":
		return 2
	}
	return 3
}

// Merge keeps the first of each id and ranks by severity, then reviewer, file,
// line and title.
func Merge(lists ...[]Finding) []Finding {
	seen := map[string]bool{}
	var out []Finding
	for _, l := range lists {
		for _, f := range l {
			if !seen[f.ID] {
				seen[f.ID] = true
				out = append(out, f)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if ra, rb := severityRank(a.Severity), severityRank(b.Severity); ra != rb {
			return ra < rb
		}
		if a.Reviewer != b.Reviewer {
			return a.Reviewer < b.Reviewer
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Title < b.Title
	})
	return out
}
