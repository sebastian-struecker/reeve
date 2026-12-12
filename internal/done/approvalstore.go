package done

import (
	"fmt"

	"github.com/sebastian-struecker/reeve/internal/state"
)

// savePending keeps what waits for the human, or removes the file when
// nothing does. A run that stopped before it read all of the branch's
// changes leaves the last one as it was.
func (r *run) savePending() {
	if !r.read {
		return
	}
	if err := r.work.SavePending(r.branch, state.Pending{Head: r.headSHA, Items: r.waiting()}); err != nil {
		fmt.Fprintf(r.o.Stderr, "reeve done: warning: what waits for approval wasn't kept for reeve approve: %v\n", err)
	}
}
