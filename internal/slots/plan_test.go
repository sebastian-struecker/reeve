package slots

import (
	"slices"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
)

// An audit blocks only when a dependency file changed, or at strict; the
// other slots always block.
func TestPlanAudit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		level   string
		slot    string
		changed []string
		unknown bool
		blocks  bool
	}{
		{"a dependency file changed: blocks", "standard", "audit", []string{"web/package-lock.json"}, false, true},
		{"only sources changed: not blocking", "standard", "audit", []string{"main.go"}, false, false},
		{"strict: blocks", "strict", "audit", nil, false, true},
		{"the diff failed: blocks", "standard", "audit", nil, true, true},
		{"not audit: blocks", "standard", "test", []string{"main.go"}, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			l := settings(t, config.VersionLine()+"level: "+c.level+"\ncommands: {test: t, audit: [a, b]}\n")
			steps := Plan(PlanInput{Settings: l.Settings, Changed: c.changed, ChangedUnknown: c.unknown}, c.slot)
			if len(steps) == 0 {
				t.Fatal("no steps")
			}
			for _, s := range steps {
				if s.NotBlocking == c.blocks {
					t.Errorf("%s: not blocking %v", s.Name(), s.NotBlocking)
				}
			}
		})
	}
}

// The lines a branch adds come after main's, marked; an added audit line
// blocks as main's do. A branch that changes main's line adds none.
func TestPlanBranchLines(t *testing.T) {
	t.Parallel()
	l := settings(t, config.VersionLine()+"commands: {test: t, audit: a}\n")
	branch := &config.Config{Commands: config.Commands{
		Test:  config.Lines{{Run: "t"}, {Run: "t2"}},
		Audit: config.Lines{{Run: "a"}, {Run: "a2"}},
	}}
	changed := &config.Config{Commands: config.Commands{Test: config.Lines{{Run: "t -v"}, {Run: "t2"}}}}
	cases := []struct {
		name   string
		branch *config.Config
		slot   string
		want   []string
	}{
		{"no branch config", nil, "test", []string{"t main"}},
		{"added test line", branch, "test", []string{"t main", "t2 added"}},
		{"added audit line", branch, "audit", []string{"a main notblocking", "a2 added notblocking"}},
		{"none in lint", branch, "lint", nil},
		{"changed main's line: waits", changed, "test", []string{"t main"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, s := range Plan(PlanInput{Settings: l.Settings, Branch: c.branch, Changed: []string{"main.go"}}, c.slot) {
				g := s.Line.Run + " main"
				if s.Added {
					g = s.Line.Run + " added"
				}
				if s.NotBlocking {
					g += " notblocking"
				}
				got = append(got, g)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
