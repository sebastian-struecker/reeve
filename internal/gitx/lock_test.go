package gitx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func TestRefLockHeld(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"no error", nil, false},
		{"another git holds the ref", errors.New("git update-ref: fatal: cannot lock ref 'refs/heads/main': Unable to create '/r/.git/refs/heads/main.lock': File exists. (exit status 128)"), true},
		{"the ref moved on", errors.New("git update-ref: fatal: cannot lock ref 'refs/heads/main': is at 1 but expected 2 (exit status 128)"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := refLockHeld(tt.err); got != tt.want {
				t.Errorf("refLockHeld = %v, want %v", got, tt.want)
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
			err := retryLocked(4, 10, func(d time.Duration) { waits = append(waits, d) }, lockHeld, func() error {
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

// Boundary: git fetch into the tracking ref another fetch is moving.
func TestFetchBranchWhileOthersFetch(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, nil)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, repo, "clone", "-q", "--bare", repo, remote)
	git(t, repo, "remote", "add", "origin", remote)
	other := filepath.Join(t.TempDir(), "other")
	git(t, repo, "clone", "-q", remote, other)
	git(t, other, "commit", "-q", "--allow-empty", "-m", "merged elsewhere")
	git(t, other, "push", "-q", "origin", "main")
	const fetchers = 6
	errs := make([]error, fetchers)
	var wg sync.WaitGroup
	for i := range fetchers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = FetchBranch(repo, "origin", "main")
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("fetch %d: %v", i, err)
		}
	}
}

// Boundary: git's lock file on main, held by another git for a while.
func TestMoveBranchWaitsForTheLock(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, nil)
	from := strings.TrimSpace(git(t, repo, "rev-parse", "main"))
	git(t, repo, "commit", "-q", "--allow-empty", "-m", "next")
	to := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))
	git(t, repo, "update-ref", "refs/heads/main", from)
	lock := filepath.Join(repo, ".git", "refs", "heads", "main.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = os.Remove(lock)
	}()
	if err := MoveBranch(repo, "main", to, from); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(git(t, repo, "rev-parse", "main")); got != to {
		t.Errorf("main at %s, want %s", got, to)
	}
}
