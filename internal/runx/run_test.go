package runx

import (
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestShellQuote(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, in, want string }{
		{"a safe word stays bare", "coverage-disabled-connector", "coverage-disabled-connector"},
		{"path characters stay bare", "a/b.c:d=e+f,g@h%i", "a/b.c:d=e+f,g@h%i"},
		{"empty is quoted", "", "''"},
		{"a space is quoted", "two words", "'two words'"},
		{"a dollar is quoted", "$HOME", "'$HOME'"},
		{"a quote is closed, escaped and reopened", "it's", `'it'\''s'`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := ShellQuote(c.in); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestQuoteArgs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"each word with a leading space", []string{"two words", "$HOME", "'q'"}, ` 'two words' '$HOME' ''\''q'\'''`},
		{"bare words", []string{"-v", "./..."}, " -v ./..."},
		{"no args", nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := QuoteArgs(c.args); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

// Boundary: sh reads ShellQuote's words back as the strings.
func TestShellQuoteRoundTrips(t *testing.T) {
	testenv.Integration(t)
	for _, s := range []string{"plain", "case-1.json", "", "two words", "it's", "$HOME", "a\"b", "`x`", "*", "back\\slash", "new\nline"} {
		out, err := exec.Command("sh", "-c", "printf %s "+ShellQuote(s)).Output()
		if err != nil || string(out) != s {
			t.Errorf("ShellQuote(%q) = %s gives %q (%v)", s, ShellQuote(s), out, err)
		}
	}
}

func TestForwards(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		sig      syscall.Signal
		ownGroup bool
		want     bool
	}{
		{"its own group gets SIGINT from reeve", syscall.SIGINT, true, true},
		{"its own group gets SIGQUIT from reeve", syscall.SIGQUIT, true, true},
		{"reeve's group gets SIGINT from the terminal", syscall.SIGINT, false, false},
		{"reeve's group gets SIGQUIT from the terminal", syscall.SIGQUIT, false, false},
		{"SIGTERM is passed on in reeve's group", syscall.SIGTERM, false, true},
		{"SIGHUP is passed on in reeve's group", syscall.SIGHUP, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := forwards(c.sig, c.ownGroup); got != c.want {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestOutcome(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		st       exitStatus
		got      syscall.Signal
		code     int
		signaled bool
	}{
		{"success", exitStatus{}, 0, 0, false},
		{"an exit code", exitStatus{code: 3}, 0, 3, false},
		{"killed by a signal", exitStatus{signal: syscall.SIGKILL}, 0, 137, true},
		{"its own signal wins over reeve's", exitStatus{signal: syscall.SIGKILL}, syscall.SIGTERM, 137, true},
		{"reeve passed a signal on and it exited", exitStatus{code: 1}, syscall.SIGINT, 130, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			code, signaled := outcome(c.st, c.got)
			if code != c.code || signaled != c.signaled {
				t.Errorf("got %d %v, want %d %v", code, signaled, c.code, c.signaled)
			}
		})
	}
}

func TestStatusOf(t *testing.T) {
	t.Parallel()
	if st, err := statusOf(nil); st != (exitStatus{}) || err != nil {
		t.Errorf("nil: %+v %v", st, err)
	}
	if st, err := statusOf(exec.ErrWaitDelay); st != (exitStatus{}) || err != nil {
		t.Errorf("ErrWaitDelay: %+v %v", st, err)
	}
	other := errors.New("wait failed")
	if _, err := statusOf(other); err != other {
		t.Errorf("another error: %v", err)
	}
}

// Boundary: sh's exit codes and a signal that kills it.
func TestShellEnvExitCodes(t *testing.T) {
	testenv.Integration(t)
	for _, c := range []struct {
		line     string
		code     int
		signaled bool
	}{
		{"true", 0, false},
		{"exit 3", 3, false},
		{"kill -TERM $$", 143, true},
	} {
		code, signaled, err := ShellEnv(t.TempDir(), c.line, nil, 0, Streams{})
		if err != nil || code != c.code || signaled != c.signaled {
			t.Errorf("%s: %d %v %v, want %d %v", c.line, code, signaled, err, c.code, c.signaled)
		}
	}
}

// Boundary: the environment sh gets.
func TestShellEnvAddsVariables(t *testing.T) {
	testenv.Integration(t)
	var out strings.Builder
	code, _, err := ShellEnv(t.TempDir(), `printf %s "$REEVE_REVIEWER"`, []string{"REEVE_REVIEWER=1"}, 0, Streams{Stdout: &out})
	if err != nil || code != 0 || out.String() != "1" {
		t.Fatalf("code %d err %v out %q", code, err, out.String())
	}
}

// Boundary: killing sh's process group at the timeout.
func TestShellEnvKillsOnTimeout(t *testing.T) {
	testenv.Integration(t)
	start := time.Now()
	_, _, err := ShellEnv(t.TempDir(), "sleep 5; echo late", nil, 200*time.Millisecond, Streams{Stdin: strings.NewReader("")})
	if err != ErrTimeout {
		t.Fatalf("err %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
}
