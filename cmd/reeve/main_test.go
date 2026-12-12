package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// human is a person at a terminal, on the real clock.
var human = host{now: time.Now}

func TestVersion(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	if code := run(human, []string{"--version"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errb.String())
	}
	if got := out.String(); got != "reeve dev\n" {
		t.Fatalf("got %q", got)
	}
}

func TestUnknownCommandExits2(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	if code := run(human, []string{"nope"}, &out, &errb); code != exitUsage {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(errb.String(), `unknown command "nope"`) || !strings.Contains(errb.String(), "usage: reeve") {
		t.Fatalf("stderr %q", errb.String())
	}
}

func TestNoArgsPrintsUsageAndExits2(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	if code := run(human, nil, &out, &errb); code != exitUsage {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(errb.String(), "usage: reeve") {
		t.Fatalf("stderr %q", errb.String())
	}
}

func TestHelpPrintsUsageToStdoutAndExits0(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"help", "-h", "--help"} {
		var out, errb bytes.Buffer
		if code := run(human, []string{arg}, &out, &errb); code != exitOK {
			t.Fatalf("%s: exit %d", arg, code)
		}
		if !strings.Contains(out.String(), "usage: reeve") {
			t.Fatalf("%s: stdout %q", arg, out.String())
		}
	}
}

// A hook exiting 2 blocks the tool call in Claude Code, so a wiring
// mistake (no event) must exit 1.
func TestHookUsageNeverExits2(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"hook"}, {"hook", "--help"}, {"hook", "--provider", "nope", "PreToolUse"}} {
		var out, errb bytes.Buffer
		if code := run(human, args, &out, &errb); code != exitFail || !strings.HasPrefix(errb.String(), "reeve hook: usage: reeve hook [--provider ") {
			t.Errorf("%q: exit %d, stderr %q", args, code, errb.String())
		}
	}
}

func TestDispatchPassesArgsAndExitCode(t *testing.T) {
	var gotArgs []string
	commands["fake"] = command{
		summary: "a fake command",
		run: func(_ host, dir string, args []string, stdout, stderr io.Writer) int {
			gotArgs = args
			return exitNeedsYou
		},
	}
	defer delete(commands, "fake")

	var out, errb bytes.Buffer
	if code := run(human, []string{"fake", "a", "--b"}, &out, &errb); code != exitNeedsYou {
		t.Fatalf("exit %d", code)
	}
	if strings.Join(gotArgs, " ") != "a --b" {
		t.Fatalf("args %q", gotArgs)
	}
	out.Reset()
	run(human, []string{"help"}, &out, &errb)
	if !strings.Contains(out.String(), "fake") || !strings.Contains(out.String(), "a fake command") {
		t.Fatalf("usage lacks registered command: %q", out.String())
	}
}

// reeve refuses the human-only flags and commands itself, for tools whose hook
// doesn't block them.
// Boundary: the human run of remove reaches git.
func TestAgentIsRefusedHumanOnly(t *testing.T) {
	testenv.Integration(t)
	t.Chdir(t.TempDir())
	ran := false
	commands["fake"] = command{run: func(host, string, []string, io.Writer, io.Writer) int { ran = true; return exitOK }}
	defer delete(commands, "fake")

	for _, agent := range []bool{true, false} {
		h := host{agent: func() bool { return agent }, now: time.Now}
		for _, args := range [][]string{{"fake", "--force"}, {"fake", "x", "-skip-review=true"}, {"remove"}} {
			ran = false
			var out, errb bytes.Buffer
			code := run(h, args, &out, &errb)
			if agent && (code != exitNeedsYou || ran || !strings.Contains(errb.String(), "human-only")) {
				t.Errorf("agent %v: exit %d, ran %v, %q", args, code, ran, errb.String())
			}
			if !agent && strings.Contains(errb.String(), "human-only") {
				t.Errorf("human %v refused: %q", args, errb.String())
			}
		}
		ran = false
		var out, errb bytes.Buffer
		if code := run(h, []string{"fake", "--", "--force"}, &out, &errb); code != exitOK || !ran {
			t.Errorf("agent %v: a flag after -- is an argument; exit %d, %q", agent, code, errb.String())
		}
	}
}

// reeve done asks for approval only on a terminal with no agent running reeve,
// since an agent can fake a terminal.
func TestCanApprove(t *testing.T) {
	t.Parallel()
	agent := func() bool { return true }
	for _, tc := range []struct {
		name string
		h    host
		want bool
	}{
		{"a human on a terminal", host{tty: true}, true},
		{"no terminal", host{}, false},
		{"an agent on a faked terminal", host{tty: true, agent: agent}, false},
	} {
		if got := tc.h.canApprove(); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
}

func TestHumanOnly(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		agent bool
		args  []string
		want  string
	}{
		{"a human may", false, []string{"init", "--no-git-hooks"}, ""},
		{"a human-only flag", true, []string{"init", "--no-git-hooks"},
			"`--no-git-hooks` is a human-only flag, and an agent ran this reeve: only the human may skip a step, from their own terminal. Run the command without it."},
		{"a human-only command", true, []string{"remove"},
			"`reeve remove` is human-only, and an agent ran this reeve. Ask the human to run it in their own terminal."},
		{"approving", true, []string{"approve", "fix/x"},
			"`reeve approve` is human-only, and an agent ran this reeve. Ask the human to run it in their own terminal."},
		{"approving in the session", true, []string{"approve", "--in-session", "--id", "x", "fix/x"}, ""},
		{"approving in the session, one dash", true, []string{"approve", "-in-session", "fix/x"}, ""},
		{"in-session set false", true, []string{"approve", "--in-session=false", "fix/x"}, "`reeve approve` is human-only, and an agent ran this reeve. Ask the human to run it in their own terminal."},
		{"in-session with a value", true, []string{"approve", "--in-session=true", "fix/x"}, "`reeve approve` is human-only, and an agent ran this reeve. Ask the human to run it in their own terminal."},
		{"in-session after --", true, []string{"approve", "--", "--in-session"}, "`reeve approve` is human-only, and an agent ran this reeve. Ask the human to run it in their own terminal."},
		{"a flag's name as an argument", true, []string{"done", "--", "--force"}, ""},
		{"other flags", true, []string{"done", "--draft"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := humanOnly(tt.agent, tt.args); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}
