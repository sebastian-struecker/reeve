package gitx

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestLockHeld(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"no error", nil, false},
		{"the config's lock", errors.New("git config --local a b: error: could not lock config file .git/config: File exists (exit status 255)"), true},
		{"a ref another fetch moved", errors.New("git fetch: error: cannot lock ref 'refs/remotes/origin/main': is at 1 but expected 2 (exit status 1)"), true},
		{"the index's lock", errors.New("git merge: fatal: Unable to create '/r/.git/index.lock': File exists. (exit status 128)"), true},
		{"a ref a folder is in the way of", errors.New("git fetch: error: cannot lock ref 'refs/remotes/origin/x': 'refs/remotes/origin/x/y' exists; cannot create 'refs/remotes/origin/x' (exit status 1)"), false},
		{"another failure", errors.New("git fetch: fatal: could not read from remote repository (exit status 128)"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := lockHeld(tt.err); got != tt.want {
				t.Errorf("lockHeld = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRetryLocked(t *testing.T) {
	t.Parallel()
	locked := errors.New("could not lock config file .git/config: File exists")
	other := errors.New("bad config key")
	tests := []struct {
		name    string
		results []error // what each try returns, the last one from then on
		tries   int     // tries made
		waits   []time.Duration
		want    error
	}{
		{"works at once", []error{nil}, 1, nil, nil},
		{"works once the lock is free", []error{locked, locked, nil}, 3, []time.Duration{10, 20}, nil},
		{"a lock held too long", []error{locked}, 4, []time.Duration{10, 20, 40}, locked},
		{"another error isn't retried", []error{other}, 1, nil, other},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var waits []time.Duration
			n := 0
			err := retryLocked(4, 10, func(d time.Duration) { waits = append(waits, d) }, func() error {
				n++
				return tt.results[min(n, len(tt.results))-1]
			})
			if err != tt.want || n != tt.tries || fmt.Sprint(waits) != fmt.Sprint(tt.waits) {
				t.Errorf("got %v after %d tries, waits %v; want %v after %d, waits %v", err, n, waits, tt.want, tt.tries, tt.waits)
			}
		})
	}
}

// Boundary: git's lock on .git/config, taken by several gits at once.
func TestConfigSetWhileOthersWrite(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, nil)
	const writers = 8
	errs := make([]error, writers)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = ConfigSet(repo, fmt.Sprintf("branch.s%d.reeve-type", i), "fix")
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("writer %d: %v", i, err)
		}
	}
	if m, err := ConfigGetRegexp(repo, `reeve-type$`); err != nil || len(m) != writers {
		t.Errorf("%d keys written (%v), want %d", len(m), err, writers)
	}
}
