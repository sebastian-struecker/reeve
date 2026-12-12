package done

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/state"
)

func (c *fakeClock) sleep(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func TestCanWait(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		until time.Time
		waits bool
	}{
		{"no deadline", time.Time{}, false},
		{"time left", now.Add(5 * time.Minute), true},
		{"too little left", now.Add(minWait - time.Second), false},
		{"past it", now.Add(-time.Minute), false},
	} {
		if got := canWait(tc.until, now); got != tc.waits {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}

func TestApproveHint(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 2, 3, 12, 0, 0, time.UTC)
	if got, want := approveHint("fix/y", at, true), "The human runs `reeve approve fix/y` in their terminal; reeve done waits for it until 03:12, then pushes."; got != want {
		t.Errorf("waits: %q", got)
	}
	if got, want := approveHint("fix/y", at, false), "The human runs `reeve approve fix/y` in their terminal; then run reeve done again."; got != want {
		t.Errorf("no wait: %q", got)
	}
}

// waitingRun is a run whose push would need the change to Makefile
// approved, on a fake clock that only sleeps move.
func waitingRun(t *testing.T, wait time.Duration) (*run, *fakeClock, func() string) {
	t.Helper()
	r, out := fakeRun(t, approvals)
	clock := newFakeClock()
	r.d.now, r.d.sleep = clock.now, clock.sleep
	r.asks, r.read = oneAsk, true
	r.o.ApprovalUntil = clock.now().Add(wait)
	return r, clock, out.String
}

func TestPollApprovalsSeesTheApproval(t *testing.T) {
	t.Parallel()
	r, clock, _ := waitingRun(t, 5*time.Minute)
	sleeps := 0
	r.d.sleep = func(d time.Duration) {
		clock.sleep(d)
		if sleeps++; sleeps == 3 { // the human runs reeve approve
			if err := r.work.SaveApprovals(r.branch, state.WithApprovals(nil, r.waiting(), "now", "")); err != nil {
				t.Error(err)
			}
		}
	}
	if ok, err := r.pollApprovals(r.o.ApprovalUntil); !ok || err != nil {
		t.Fatalf("no approval seen: %v", err)
	}
	if sleeps != 3 || r.needsApproval() {
		t.Errorf("sleeps %d, still waiting %v", sleeps, r.waiting())
	}
}

func TestWaitForYouGivesUp(t *testing.T) {
	t.Parallel()
	r, clock, out := waitingRun(t, 5*time.Minute)
	start := clock.now()
	if code := r.waitForYou(); code != ExitNeedsYou {
		t.Fatalf("code %d", code)
	}
	if got := clock.now().Sub(start); got != 5*time.Minute {
		t.Errorf("waited %v", got)
	}
	if p, err := r.work.LoadPending(r.branch); err != nil || len(p.Items) != 1 {
		t.Errorf("pending for reeve approve: %+v %v", p, err)
	}
	for _, want := range []string{
		"Needs you: the change to Makefile to approve. The human runs `reeve approve feature/x` in their terminal; reeve done waits for it until 03:09, then pushes.\n",
		"No approval by 03:09. The human runs `reeve approve feature/x` in their terminal; then run reeve done again.\n",
	} {
		if !strings.Contains(out(), want) {
			t.Errorf("no %q in\n%s", want, out())
		}
	}
	if s := r.steps[len(r.steps)-1]; s.Name != approvalStep || s.Status != Wait {
		t.Errorf("step %+v", s)
	}
}

// A file in the approvals' place can't be read: the run says so, not that
// no approval came, and ends waiting for the human.
func TestWaitForYouUnreadableApprovals(t *testing.T) {
	t.Parallel()
	r, _, out := waitingRun(t, 5*time.Minute)
	if err := os.MkdirAll(r.work.Approvals(r.branch), 0o755); err != nil {
		t.Fatal(err)
	}
	if code := r.waitForYou(); code != ExitNeedsYou || strings.Contains(out(), "No approval by") || !strings.Contains(out(), "can't read the approvals") {
		t.Errorf("code %d\n%s", code, out())
	}
}
