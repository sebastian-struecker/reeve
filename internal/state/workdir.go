// Package state owns reeve's state: the working dir in .git/reeve/, session state
// in git config, and the sessions and their counts.
package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
)

// WorkDir is $(git rev-parse --git-common-dir)/reeve/, shared by every worktree.
type WorkDir struct {
	Dir string
}

// Open creates nothing.
func Open(dir string) (*WorkDir, error) {
	common, err := gitx.CommonDir(dir)
	if err != nil {
		return nil, err
	}
	return &WorkDir{Dir: filepath.Join(fsx.Real(common), "reeve")}, nil
}

func (w *WorkDir) Ensure() error {
	if err := os.MkdirAll(w.Dir, 0o755); err != nil {
		return fmt.Errorf("create reeve working dir: %w", err)
	}
	return nil
}

func (w *WorkDir) branchFile(prefix, branch, ext string) string {
	return filepath.Join(w.Dir, prefix+"-"+sanitizeBranch(branch)+ext)
}

func (w *WorkDir) Report(branch string) string { return w.branchFile("report", branch, ".md") }

// SetupLog holds reeve start's full setup output; the agent sees only its end.
func (w *WorkDir) SetupLog(branch string) string { return w.branchFile("setup", branch, ".log") }

// Outcome holds how the last reeve done ended, for reeve status.
func (w *WorkDir) Outcome(branch string) string { return w.branchFile("outcome", branch, ".json") }

// Outcome is the Outcome file: a few words such as "pushed", and the commit
// that run checked.
type Outcome struct {
	State string `json:"state"`
	Head  string `json:"head,omitempty"`
}

func (w *WorkDir) Answers(branch string) string { return w.branchFile("answers", branch, ".json") }

func (w *WorkDir) Review(branch string) string { return w.branchFile("review", branch, ".json") }

// Declined is the pull request snippet listing the findings the agent
// declined, written by the push that carried them.
func (w *WorkDir) Declined(branch string) string { return w.branchFile("declined", branch, ".md") }

// Passed holds the lint and test steps that passed on the branch's tree.
func (w *WorkDir) Passed(branch string) string { return w.branchFile("passed", branch, ".json") }

// Pending is what the last reeve done left for the human to approve.
func (w *WorkDir) Pending(branch string) string { return w.branchFile("pending", branch, ".json") }

func (w *WorkDir) InitRecord() string { return filepath.Join(w.Dir, "init.json") }

// sanitizeBranch maps a branch name to a flat, unambiguous file-name part:
// `/` becomes `__`; a `_` next to another `_` or a `/` is escaped, so `__`
// in the result always stands for `/`; letters, digits, `.`, `-` and lone
// `_` stay; every other byte is %-escaped.
func sanitizeBranch(branch string) string {
	var b strings.Builder
	for i := range len(branch) {
		c := branch[i]
		switch {
		case c == '/':
			b.WriteString("__")
		case c == '_':
			prevSep := i > 0 && (branch[i-1] == '_' || branch[i-1] == '/')
			nextSep := i+1 < len(branch) && (branch[i+1] == '_' || branch[i+1] == '/')
			if prevSep || nextSep {
				b.WriteString("%5F")
			} else {
				b.WriteByte(c)
			}
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '-':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
