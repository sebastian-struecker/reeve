package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/sebastian-struecker/reeve/internal/done"
	"github.com/sebastian-struecker/reeve/internal/flow"
	"github.com/sebastian-struecker/reeve/internal/provider"
)

func init() {
	commands["done"] = command{"finish the session: rebase, checks, review, tests, push", runDone}
	commands["answer"] = command{`answer a review finding: reeve answer <id> fixed|"reason"`, runAnswer}
	commands["report"] = command{"print the last reeve done report: reeve report [branch]", runReport}
	commands["approve"] = command{"approve what a session's reeve done waits for (human-only): reeve approve [--test-delete <path>]... [branch]", runApprove}
}

func runApprove(h host, dir string, args []string, stdout, stderr io.Writer) int {
	const use = "usage: reeve approve [--test-delete <path>]... [branch]"
	fs := newFlags("approve", stderr)
	var deletes paths
	fs.Var(&deletes, "test-delete", "approve deleting this test file main has, before the agent does (repeatable)")
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 1 {
		return usageErr(stderr, "approve", use)
	}
	code, err := done.Approve(done.ApproveOptions{Dir: dir, Branch: fs.Arg(0), TestDeletes: deletes, Stdin: os.Stdin, Stdout: stdout,
		TTY: h.canApprove(), Now: h.now})
	if err != nil {
		return fail(stderr, "approve", err)
	}
	return code
}

// paths is a flag given once per path.
type paths []string

func (p *paths) String() string { return strings.Join(*p, ", ") }

func (p *paths) Set(s string) error {
	*p = append(*p, s)
	return nil
}

func runReport(_ host, dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("report", stderr)
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 1 {
		return usageErr(stderr, "report", "usage: reeve report [branch]")
	}
	if err := done.PrintReport(dir, fs.Arg(0), stdout); err != nil {
		return fail(stderr, "report", err)
	}
	return exitOK
}

func runDone(h host, dir string, args []string, stdout, stderr io.Writer) int {
	const use = "usage: reeve done [--draft] [--skip-review] [--skip-checks] [--skip-tests] [--force]"
	fs := newFlags("done", stderr)
	draft := fs.Bool("draft", false, "run everything, never push")
	var sk done.Skips
	fs.BoolVar(&sk.Review, "skip-review", false, "human-only: skip the reviewers")
	fs.BoolVar(&sk.Checks, "skip-checks", false, "human-only: skip lint and audit and the secrets scan")
	fs.BoolVar(&sk.Tests, "skip-tests", false, "human-only: skip reeve test")
	fs.BoolVar(&sk.Force, "force", false, "human-only: push with unanswered findings")
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 0 {
		return usageErr(stderr, "done", "takes no arguments; "+use)
	}
	until := approvalUntil(h.now(), agentTools(os.Getenv, provider.All()), provider.All())
	return done.Run(done.Options{Dir: dir, Stdout: stdout, Stderr: stderr, Draft: *draft, Skips: sk, Version: version, SyncMain: flow.SyncMain,
		ApprovalUntil: until})
}

func runAnswer(_ host, dir string, args []string, stdout, stderr io.Writer) int {
	const use = `usage: reeve answer <finding-id> fixed|"reason for not fixing"`
	if len(args) == 1 && isHelp(args[0]) {
		fmt.Fprintln(stdout, use) // asking for help is not an error
		return exitOK
	}
	if len(args) != 2 || strings.TrimSpace(args[1]) == "" || strings.HasPrefix(args[0], "-") {
		return usageErr(stderr, "answer", use)
	}
	got, err := done.Answer(done.AnswerOptions{Dir: dir, ID: args[0], Answer: args[1]})
	if errors.Is(err, done.ErrUnknownFinding) {
		fmt.Fprintf(stderr, "reeve answer: %s\n", strings.TrimPrefix(err.Error(), done.ErrUnknownFinding.Error()+": "))
		return exitFail
	}
	if err != nil {
		return fail(stderr, "answer", err)
	}
	fmt.Fprintf(stdout, "answered %s: %s\n", args[0], got)
	return exitOK
}

// approvalMargin is what an agent's reeve done leaves of its tool's
// long_timeout for the push and the report after the human approves.
const approvalMargin = 3 * time.Minute

// approvalUntil is when reeve done stops waiting for reeve approve: before
// the timeout of the agent tool running it. A human, or a tool with no
// long_timeout, gets exit 3 at once.
func approvalUntil(now time.Time, tools []string, ps []*provider.Provider) time.Time {
	if len(tools) != 1 {
		return time.Time{}
	}
	for _, p := range ps {
		if p.ID == tools[0] && p.LongTimeout > approvalMargin {
			return now.Add(p.LongTimeout - approvalMargin)
		}
	}
	return time.Time{}
}
