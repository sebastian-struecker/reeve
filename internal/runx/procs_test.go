package runx

import (
	"reflect"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestAncestors(t *testing.T) {
	t.Parallel()
	ps := `    1     0 /sbin/launchd
   10     1 -zsh
   20    10 /usr/local/bin/node /usr/local/lib/node_modules/claude --resume
   30    20 /bin/zsh -c reeve done
   40    30 claude
`
	for _, c := range []struct {
		name, ps string
		pid      int
		want     []string
	}{
		{"nearest first, up to below init", ps, 30,
			[]string{"/bin/zsh -c reeve done", "/usr/local/bin/node /usr/local/lib/node_modules/claude --resume", "-zsh"}},
		{"a loop ends the walk", "5 6 a\n6 5 b\n", 5, []string{"a", "b"}},
		{"a missing parent ends the walk", "5 6 a\n", 5, []string{"a"}},
		{"tabs and spaces in the command line", "7 1 /a b/c\t-x  y\n", 7, []string{"/a b/c\t-x  y"}},
		{"lines that aren't processes are skipped", "PID PPID ARGS\n\n7 1 x\nbad 1 y\n", 7, []string{"x"}},
		{"no ps output", "", 30, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := ancestors(c.ps, c.pid); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// Boundary: ps on this machine.
func TestAncestorsFindsThisTestsParents(t *testing.T) {
	testenv.Integration(t)
	if Ancestors() == nil {
		t.Error("this test's own parents: none found")
	}
}

func TestRuns(t *testing.T) {
	t.Parallel()
	for args, want := range map[string]bool{
		"claude":                                 true,
		"claude --resume":                        true,
		"claude\t-p":                             true,
		"/Applications/Foo Bar/claude --x":       true,
		"/usr/local/bin/node /usr/lib/claude -p": true,
		"node /opt/My Tools/claude":              true,
		"claude-helper":                          false,
		"/usr/bin/myclaude":                      false,
		"vim notes/claude.md":                    false,
		"-zsh":                                   false,
	} {
		if got := Runs(args, "claude"); got != want {
			t.Errorf("%q: %v, want %v", args, got, want)
		}
	}
}
