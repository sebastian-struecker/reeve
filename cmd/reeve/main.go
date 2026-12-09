// Command reeve is the quality gate CLI for coding agents.
package main

import (
	"fmt"
	"io"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/sebastian-struecker/reeve/internal/done"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/runx"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

// Exit codes: reeve done's, which every command shares.
const (
	exitOK       = done.ExitOK
	exitFail     = done.ExitFail
	exitUsage    = done.ExitUsage
	exitNeedsYou = done.ExitNeedsYou // a human has to act
)

type command struct {
	summary string
	run     func(h host, dir string, args []string, stdout, stderr io.Writer) int
}

// commands is the dispatch table, and reeve's one list of commands.
var commands = map[string]command{}

// host is what reeve learns from the machine it runs on, once per call. Only
// main reads the machine; tests and the scripts' REEVETEST_* hooks build a host.
type host struct {
	agent func() bool      // an agent runs this reeve; asked only when a command needs it
	now   func() time.Time // the hook's clock
	// tty needs stdin and stdout both terminals (reeve never opens /dev/tty), so
	// an agent's Bash is not one.
	tty bool
	// approvalWait is how long after it starts an agent's reeve done waits
	// for reeve approve: within the plugins' 10-minute timeout for it.
	approvalWait time.Duration
}

// inAgent is false for a host without a check, as in tests.
func (h host) inAgent() bool { return h.agent != nil && h.agent() }

// canApprove: an agent can fake a terminal (`script`), so approvals also
// need no agent.
func (h host) canApprove() bool { return h.tty && !h.inAgent() }

func machine(above func() bool) host {
	return host{
		agent: sync.OnceValue(func() bool { return detectAgent(os.Getenv, provider.All(), above) }),
		now:   time.Now,
		tty:   runx.IsTerminal(os.Stdin) && runx.IsTerminal(os.Stdout),

		approvalWait: 8 * time.Minute,
	}
}

func main() {
	ps := provider.All()
	os.Exit(run(machine(func() bool { return agentAbove(ps) }), os.Args[1:], os.Stdout, os.Stderr))
}

func run(h host, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return exitUsage
	}
	switch args[0] {
	case "--version", "version":
		fmt.Fprintf(stdout, "reeve %s\n", version)
		return exitOK
	case "help", "-h", "--help":
		usage(stdout)
		return exitOK
	}
	c, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "reeve: unknown command %q\n", args[0])
		usage(stderr)
		return exitUsage
	}
	// reeve hook takes its directory from the payload.
	dir, err := os.Getwd()
	if err != nil && args[0] != "hook" {
		return fail(stderr, args[0], err)
	}
	if reason := humanOnly(h.inAgent(), args); reason != "" {
		fmt.Fprintf(stderr, "reeve %s: %s\n", args[0], reason)
		return exitNeedsYou
	}
	return c.run(h, dir, args[1:], stdout, stderr)
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "reeve, the quality gate for coding agents")
	fmt.Fprintln(w, "\nusage: reeve <command> [arguments]")
	fmt.Fprintln(w, "\ncommands:")
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(w, "  %-10s %s\n", n, commands[n].summary)
	}
	fmt.Fprintf(w, "  %-10s %s\n", "version", "print the reeve version")
}
