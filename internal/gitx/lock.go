package gitx

import (
	"strings"
	"time"
)

// Several sessions share one clone: their reeves write .git/config and fetch
// and move main at the same moment, and git takes a lock file for each and
// refuses at once when another git holds it. Most of those locks are held
// for milliseconds, but main's is held while reeve's reference-transaction
// hook asks the remote for main, which can take seconds. So the writes below
// wait and try again, for about ten seconds in all.

const lockTries = 10

// lockWait is the first wait; each later one doubles it.
const lockWait = 20 * time.Millisecond

// lockHeld: git refused because another git holds the lock it needs (the
// config's, the index's), or moved the ref it was about to move. A ref that
// can't be made for good (a folder in its way) isn't retried. git runs with
// its messages in English (cleanEnv), so they can be matched.
func lockHeld(err error) bool {
	return refLockHeld(err) || err != nil && (strings.Contains(err.Error(), "could not lock config file") ||
		strings.Contains(err.Error(), "cannot lock ref") && strings.Contains(err.Error(), "but expected"))
}

// refLockHeld: another git holds the lock file. A ref that has moved from
// the value a move expects isn't held: it won't move back.
func refLockHeld(err error) bool {
	return err != nil && strings.Contains(err.Error(), ".lock': File exists")
}

// retryLocked runs try up to tries times while held says git refused on a
// lock, waiting wait, then twice as long, and so on, in between.
func retryLocked(tries int, wait time.Duration, sleep func(time.Duration), held func(error) bool, try func() error) error {
	err := try()
	for i := 1; i < tries && held(err); i++ {
		sleep(wait)
		wait *= 2
		err = try()
	}
	return err
}

// runLocked is run for a git command that takes a lock, retried while
// another git holds it.
func runLocked(dir string, args ...string) ([]byte, error) {
	return runRetried(dir, lockHeld, args...)
}

// runRefLocked is runLocked for an update-ref with an old value: a ref
// that moved away from it fails at once.
func runRefLocked(dir string, args ...string) ([]byte, error) {
	return runRetried(dir, refLockHeld, args...)
}

func runRetried(dir string, held func(error) bool, args ...string) ([]byte, error) {
	var out []byte
	err := retryLocked(lockTries, lockWait, time.Sleep, held, func() error {
		var err error
		out, err = run(dir, args...)
		return err
	})
	return out, err
}
