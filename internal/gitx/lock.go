package gitx

import (
	"strings"
	"time"
)

// Several sessions share one clone: their reeves write .git/config and fetch
// main at the same moment, and git takes a lock file for each and refuses
// at once when another git holds it. Those locks are held for milliseconds,
// so the writes below wait and try again.

const lockTries = 5

// lockWait is the first wait; each later one doubles it.
const lockWait = 20 * time.Millisecond

// lockHeld: git refused because another git holds the lock it needs (the
// config's, the index's), or moved the ref it was about to move. A ref that
// can't be made for good (a folder in its way) isn't retried.
func lockHeld(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "could not lock config file") ||
		strings.Contains(msg, "cannot lock ref") && strings.Contains(msg, "but expected") ||
		strings.Contains(msg, ".lock': File exists")
}

// retryLocked runs try up to tries times while git refuses on a lock, waiting
// wait, then twice as long, and so on, in between.
func retryLocked(tries int, wait time.Duration, sleep func(time.Duration), try func() error) error {
	err := try()
	for i := 1; i < tries && lockHeld(err); i++ {
		sleep(wait)
		wait *= 2
		err = try()
	}
	return err
}

// runLocked is run for a git command that takes a lock, retried while
// another git holds it.
func runLocked(dir string, args ...string) ([]byte, error) {
	var out []byte
	err := retryLocked(lockTries, lockWait, time.Sleep, func() error {
		var err error
		out, err = run(dir, args...)
		return err
	})
	return out, err
}
