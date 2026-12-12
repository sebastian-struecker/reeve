package propose

import (
	"errors"
	"testing"
)

func TestVerdictAfterRun(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		slot string
		o    outcome
		want string // status
	}{
		{"passes", "test", outcome{}, StatusOK},
		{"fails", "test", outcome{code: 1}, StatusFailed},
		{"won't start", "test", outcome{err: errors.New("no sh")}, StatusFailed},
		{"interrupted", "audit", outcome{code: 130, signaled: true}, StatusFailed},
		{"times out", "test", outcome{timedOut: true, err: errors.New("timed out")}, StatusFailed},
		{"its folder isn't committed", "test", outcome{missingDir: true}, StatusFailed},
		{"lint changes the tree", "lint", outcome{dirtied: true}, StatusFailed},
		{"a test may change the tree", "test", outcome{dirtied: true}, StatusOK},
		{"an audit that finds something still counts", "audit", outcome{code: 3}, StatusOK},
		{"an audit tool that isn't there doesn't", "audit", outcome{code: notFound}, StatusFailed},
		{"nor one that can't run", "audit", outcome{code: notExecutable}, StatusFailed},
		{"setup fails", "setup", outcome{code: 1}, StatusFailed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := verdictAfterRun(Verdict{Slot: c.slot}, c.o); got.Status != c.want {
				t.Errorf("status %s (%s), want %s", got.Status, got.Why, c.want)
			}
		})
	}
}

func TestTail(t *testing.T) {
	t.Parallel()
	if got := tail("a\nb\nc\n", 2); got != "b\nc" {
		t.Errorf("%q", got)
	}
	if got := tail("a", 2); got != "a" {
		t.Errorf("%q", got)
	}
}
