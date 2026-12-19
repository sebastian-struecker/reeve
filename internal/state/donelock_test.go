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

func TestLockHolder(t *testing.T) {
	t.Parallel()
	running := func(pid int) bool { return pid == 42 }
	tests := []struct {
		name, content string
		pid           int
		held          bool
	}{
		{"its reeve runs", "42\n", 42, true},
		{"its reeve is gone", "7\n", 7, false},
		{"no pid", "", 0, false},
		{"not a pid", "x\n", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if pid, held := lockHolder(tt.content, running); pid != tt.pid || held != tt.held {
				t.Errorf("lockHolder = %d %v, want %d %v", pid, held, tt.pid, tt.held)
			}
		})
	}
}

// Boundary: the file system, and the process table for the holder's pid.
func TestLockDone(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	w := &WorkDir{Dir: filepath.Join(t.TempDir(), "reeve")}
	release, err := w.LockDone("fix/x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.LockDone("fix/x"); !errors.Is(err, ErrDoneRunning) || !strings.Contains(err.Error(), "pid "+strconv.Itoa(os.Getpid())) {
		t.Errorf("a second lock: %v", err)
	}
	other, err := w.LockDone("fix/y")
	if err != nil {
		t.Fatalf("another branch: %v", err)
	}
	other()
	release()
	if _, err := os.Stat(w.DoneLock("fix/x")); err == nil {
		t.Error("the lock is left after release")
	}

	// A killed reeve's lock: its pid no longer runs.
	if err := os.WriteFile(w.DoneLock("fix/x"), []byte("999999999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	release, err = w.LockDone("fix/x")
	if err != nil {
		t.Fatalf("a dead reeve's lock wasn't taken over: %v", err)
	}
	release()
}
