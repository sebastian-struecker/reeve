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
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 0 {
		return usageErr(stderr, "check", "usage: reeve check [--quiet]")
	}
	return done.Check(done.CheckOptions{Dir: dir, Quiet: *quiet, Stdout: stdout, Stderr: stderr})
}
