package done

import (
	"errors"
	"fmt"
	"os"

	"github.com/sebastian-struecker/reeve/internal/state"
)

// The approvals file: what the human approved with reeve approve. Like
// reeve's other records it lives in .git/reeve/, which the hooks keep an
// agent from writing.
type approvalsFile struct {
	Approved []approval `json:"approved"`
}

// The pending file: what the last reeve done left waiting, for reeve
// approve to show. reeve done checks its own items against the approvals,
// never this file.
type pendingFile struct {
	Head  string `json:"head"`
	Items []item `json:"items"`
}

func loadApprovals(w *state.WorkDir, branch string) ([]approval, error) {
	var f approvalsFile
	if _, err := state.ReadJSON(w.Approvals(branch), &f); err != nil {
		return nil, err
	}
	return f.Approved, nil
}

func saveApprovals(w *state.WorkDir, branch string, approved []approval) error {
	if err := w.Ensure(); err != nil {
		return err
	}
	return state.WriteJSON(w.Approvals(branch), approvalsFile{Approved: approved})
}

func loadPending(w *state.WorkDir, branch string) (pendingFile, error) {
	var f pendingFile
	_, err := state.ReadJSON(w.Pending(branch), &f)
	return f, err
}

// savePending keeps what waits for the human, or removes the file when
// nothing does. A run that stopped before it read the branch's changes
// leaves the last one as it was.
func (r *run) savePending() {
	if r.headSHA == "" {
		return
	}
	if err := writePending(r.work, r.branch, pendingFile{Head: r.headSHA, Items: r.waiting()}); err != nil {
		fmt.Fprintf(r.o.Stderr, "reeve done: warning: what waits for approval wasn't kept for reeve approve: %v\n", err)
	}
}

func writePending(w *state.WorkDir, branch string, f pendingFile) error {
	if len(f.Items) == 0 {
		if err := os.Remove(w.Pending(branch)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := w.Ensure(); err != nil {
		return err
	}
	return state.WriteJSON(w.Pending(branch), f)
}
