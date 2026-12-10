package main

import (
	"io"

	"github.com/sebastian-struecker/reeve/internal/done"
)

func init() {
	commands["check"] = command{"lint, secrets scan and drift; --quiet: failures only", runCheck}
}

func runCheck(_ host, dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("check", stderr)
	quiet := fs.Bool("quiet", false, "print only the failed steps and a count of the warnings")
	if code, ok := parseNone(fs, args, "usage: reeve check [--quiet]", stdout, stderr); !ok {
		return code
	}
	return done.Check(done.CheckOptions{Dir: dir, Quiet: *quiet, Stdout: stdout, Stderr: stderr})
}
