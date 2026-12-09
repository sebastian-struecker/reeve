// Package runx runs repo-configured commands. With gitx and provider/claude
// it is one of the only packages that start other programs.
package runx

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type Streams struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
}

// Shell runs line with sh -c. signaled means the command was killed by a
// signal or reeve got one while it ran; the code is then 128+signal.
//
// On a terminal the command shares reeve's foreground process group, so it can
// read the terminal and gets Ctrl-C itself; reeve forwards SIGTERM and SIGHUP.
// Off a terminal it gets its own group and reeve forwards SIGINT, SIGQUIT,
// SIGTERM and SIGHUP to it, so nothing is orphaned. Not always its own group:
// a background group can't read the terminal (SIGTTIN would stop a dev
// server or REPL), and a foreground one means taking the terminal back.
func Shell(dir, line string, s Streams) (code int, signaled bool, err error) {
	return ShellEnv(dir, line, nil, 0, s)
}

// ErrTimeout: ShellEnv killed the command at its timeout.
var ErrTimeout = errors.New("timed out")

// waitDelay is how long a timed command's output may stay open once it exited.
const waitDelay = 5 * time.Second

// ShellEnv adds KEY=value entries to reeve's environment; a 0 timeout is none.
func ShellEnv(dir, line string, env []string, timeout time.Duration, s Streams) (code int, signaled bool, err error) {
	c := exec.Command("sh", "-c", line)
	c.Dir = dir
	c.Stdin, c.Stdout, c.Stderr = s.Stdin, s.Stdout, s.Stderr
	c.Env = append(os.Environ(), env...)
	if timeout > 0 {
		// The kill reaches the group only: a child that left it could hold
		// the output pipe open, and Wait would never return.
		c.WaitDelay = waitDelay
	}
	ownGroup := !onTerminal(s.Stdin)
	if ownGroup {
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)
	if err := c.Start(); err != nil {
		return 0, false, err
	}
	r := &relay{p: c.Process, ownGroup: ownGroup}
	stop := r.start(sigs, timeout)
	err = c.Wait()
	stop()
	if r.timedOut {
		return 0, false, ErrTimeout
	}
	st, err := statusOf(err)
	if err != nil {
		return 0, false, err
	}
	code, signaled = outcome(st, r.got)
	return code, signaled, nil
}

func onTerminal(in io.Reader) bool {
	f, ok := in.(*os.File)
	return ok && IsTerminal(f)
}

// relay passes reeve's signals on to a running command and kills it at its
// timeout.
type relay struct {
	p        *os.Process
	ownGroup bool
	got      syscall.Signal // the last terminating signal reeve passed on
	timedOut bool
}

// start relays until the returned stop is called; got and timedOut are
// safe to read after it.
func (r *relay) start(sigs <-chan os.Signal, timeout time.Duration) (stop func()) {
	var expired <-chan time.Time
	stopTimer := func() bool { return false }
	if timeout > 0 {
		t := time.NewTimer(timeout)
		expired, stopTimer = t.C, t.Stop
	}
	done, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		r.loop(sigs, expired, done)
	}()
	return func() {
		close(done)
		<-finished
		stopTimer()
	}
}

func (r *relay) loop(sigs <-chan os.Signal, expired <-chan time.Time, done <-chan struct{}) {
	for {
		select {
		case sig := <-sigs:
			if ss := sig.(syscall.Signal); forwards(ss, r.ownGroup) {
				r.send(ss)
				r.got = ss
			}
		case <-expired:
			r.timedOut = true
			r.send(syscall.SIGKILL)
		case <-done:
			return
		}
	}
}

func (r *relay) send(sig syscall.Signal) {
	if r.ownGroup {
		syscall.Kill(-r.p.Pid, sig)
		return
	}
	r.p.Signal(sig)
}

// forwards: a command in reeve's foreground group already gets the terminal's
// SIGINT and SIGQUIT itself.
func forwards(sig syscall.Signal, ownGroup bool) bool {
	return ownGroup || sig == syscall.SIGTERM || sig == syscall.SIGHUP
}

// exitStatus is how a command ended: its code, or the signal that killed it.
type exitStatus struct {
	code   int
	signal syscall.Signal
}

// statusOf reads Wait's error; another error is returned as is. ErrWaitDelay
// means the command exited 0 but something it started kept its output open.
func statusOf(err error) (exitStatus, error) {
	var exit *exec.ExitError
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay):
		return exitStatus{}, nil
	case errors.As(err, &exit):
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return exitStatus{signal: ws.Signal()}, nil
		}
		return exitStatus{code: exit.ExitCode()}, nil
	}
	return exitStatus{}, err
}

// outcome is ShellEnv's code: 128+signal when the command was killed by
// one or reeve passed one on, else its exit code.
func outcome(st exitStatus, got syscall.Signal) (code int, signaled bool) {
	switch {
	case st.signal != 0:
		return 128 + int(st.signal), true
	case got != 0:
		return 128 + int(got), true
	}
	return st.code, false
}

// QuoteArgs renders args as shell words, each with a leading space.
func QuoteArgs(args []string) string {
	var b strings.Builder
	for _, a := range args {
		b.WriteString(" " + ShellQuote(a))
	}
	return b.String()
}

func ShellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-./:=+,@%") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func IsTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), ioctlGetTermios)
	return err == nil
}

// LookPath is exec.LookPath for the packages that may not import os/exec.
func LookPath(name string) (string, error) {
	return exec.LookPath(name)
}
