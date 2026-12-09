package main

import (
	"flag"
	"io"
	"os"

	"github.com/sebastian-struecker/reeve/internal/slots"
)

func init() {
	commands["test"] = command{"run the repo's tests (each commands.test line; extra arguments go to a single line)", runSteps("test")}
	commands["lint"] = command{"run the repo's linters (each commands.lint line; extra arguments go to a single line)", runSteps("lint")}
	commands["audit"] = command{"run the repo's dependency audits (each commands.audit line; extra arguments go to a single line)", runSteps("audit")}
}

// stepArgs: --help alone is reeve's; everything else passes on, after a
// leading -- that is reeve's separator either way.
func stepArgs(args []string) ([]string, bool) {
	if len(args) == 1 && isHelp(args[0]) {
		return nil, true
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	return args, false
}

// runSteps runs every line of slot; other arguments pass on.
func runSteps(slot string) func(host, string, []string, io.Writer, io.Writer) int {
	return func(_ host, dir string, args []string, stdout, stderr io.Writer) int {
		rest, help := stepArgs(args)
		if help {
			return parseExit(newFlags(slot, stderr), flag.ErrHelp, stdout)
		}
		env, code := openSlots(dir, slot, stderr)
		if env == nil {
			return code
		}
		code, err := env.RunSteps(slot, rest, slots.Streams{Stdin: os.Stdin, Stdout: stdout, Stderr: stderr})
		if err != nil {
			return fail(stderr, slot, err)
		}
		return code
	}
}

// On failure openSlots reports and returns nil and the exit code.
func openSlots(dir, name string, stderr io.Writer) (*slots.Env, int) {
	env, err := slots.Open(dir)
	if err != nil {
		return nil, fail(stderr, name, err)
	}
	return env, exitOK
}
