package slots

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// The command runs in its own process group, so a background grandchild
// dies too; reeve returns 128+15.
func TestShellForwardsSIGTERMToTheCommandsGroup(t *testing.T) {
	testenv.Integration(t) // signals to sh and its process group
	dir := t.TempDir()
	line := `sleep 30 & echo $! > grandchild; trap 'echo cleanup; exit 0' TERM; echo ready; while :; do sleep 0.1; done`
	pr, pw := io.Pipe()
	type result struct {
		code     int
		signaled bool
		err      error
	}
	done := make(chan result, 1)
	go func() {
		code, sig, err := runx.Shell(dir, line, Streams{Stdout: pw, Stderr: pw})
		pw.Close()
		done <- result{code, sig, err}
	}()
	sc := bufio.NewScanner(pr)
	if !sc.Scan() || sc.Text() != "ready" {
		t.Fatalf("child didn't start: %q", sc.Text())
	}
	syscall.Kill(os.Getpid(), syscall.SIGTERM) // to reeve itself, as a supervisor would
	var rest []string
	for sc.Scan() {
		rest = append(rest, sc.Text())
	}
	var r result
	select {
	case r = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("reeve didn't return after SIGTERM")
	}
	if r.err != nil || r.code != 128+15 || !r.signaled {
		t.Fatalf("code %d signaled %v err %v", r.code, r.signaled, r.err)
	}
	if !strings.Contains(strings.Join(rest, "\n"), "cleanup") {
		t.Fatalf("child didn't clean up: %q", rest)
	}
	b, err := os.ReadFile(filepath.Join(dir, "grandchild"))
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	deadline := time.Now().Add(5 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("the grandchild was orphaned")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestShellChildKilledBySignal(t *testing.T) {
	testenv.Integration(t) // signals to sh and its process group
	dir := t.TempDir()
	code, sig, err := runx.Shell(dir, `kill -9 $$`, Streams{Stdout: io.Discard, Stderr: io.Discard})
	if err != nil || code != 128+9 || !sig {
		t.Fatalf("code %d signaled %v err %v", code, sig, err)
	}
}
