package state

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestHolder(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, content, want string }{
		{"a pid", "42\n", ", pid 42"},
		{"not written yet", "", ""},
		{"not a pid", "x\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := holder(tt.content); got != tt.want {
				t.Errorf("holder = %q, want %q", got, tt.want)
			}
		})
	}
}

// Boundary: flock on the lock file; a second open of it stands in for
// another reeve done, since flock locks are per open file.
func TestLockDone(t *testing.T) {
	testenv.Integration(t)
	// Not parallel: a child another test forks shares the lock's open file
	// until it execs, so the lock can outlive its release for a moment.
	w := &WorkDir{Dir: filepath.Join(t.TempDir(), "reeve")}
	release, err := w.LockDone("fix/x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.LockDone("fix/x"); !errors.Is(err, ErrDoneRunning) || !strings.Contains(err.Error(), "(fix/x, pid "+strconv.Itoa(os.Getpid())+")") {
		t.Errorf("a second lock: %v", err)
	}
	other, err := w.LockDone("fix/y")
	if err != nil {
		t.Fatalf("another branch: %v", err)
	}
	other()
	release()
	again, err := w.LockDone("fix/x")
	if err != nil {
		t.Fatalf("once given back: %v", err)
	}
	again()
}
