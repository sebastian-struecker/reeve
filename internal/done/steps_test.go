package done

import (
	"bytes"
	"testing"
	"time"
)

func TestRunStepRecordsTimeAndDefaultsToOK(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	ticks := []time.Time{t0, t0.Add(1500 * time.Millisecond)}
	d := deps{now: func() time.Time { tt := ticks[0]; ticks = ticks[1:]; return tt }}
	s := d.step("lint", func(*Step) {})
	if s.Status != OK || s.Took != 1500*time.Millisecond || s.Name != "lint" {
		t.Fatalf("got %+v", s)
	}
	var b bytes.Buffer
	printStep(&b, s)
	if got := b.String(); got != "ok      lint                      1.5s\n" {
		t.Fatalf("line %q", got)
	}
}

func TestParallelKeepsOrderAndRunsAtOnce(t *testing.T) {
	t.Parallel()
	start := time.Now()
	sleep := func(name string) func() Step {
		return func() Step { time.Sleep(200 * time.Millisecond); return Step{Name: name} }
	}
	got := parallel(sleep("a"), sleep("b"), sleep("c"))
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("took %v: not parallel", d)
	}
	if got[0].Name != "a" || got[1].Name != "b" || got[2].Name != "c" {
		t.Fatalf("order %+v", got)
	}
}
