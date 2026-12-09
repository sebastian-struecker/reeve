package slots

import (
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
