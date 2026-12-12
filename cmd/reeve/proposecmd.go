package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/sebastian-struecker/reeve/internal/propose"
)

const commandsUsage = "usage: reeve commands [--write] [--timeout 10m] < draft.yaml"

func init() {
	commands["commands"] = command{"check and run a draft of commands: (an agent's), and --write it to the config", runCommands}
}

// runCommands prints reeve's answer as JSON and exits 0 only when every
// line passed (and, with --write, was written).
func runCommands(_ host, dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("commands", stderr)
	write := fs.Bool("write", false, "once every line passed, write them to .reeve/config.yaml (never committed)")
	timeout := fs.Duration("timeout", 10*time.Minute, "how long each line may run")
	if code, ok := parseNone(fs, args, commandsUsage, stdout, stderr); !ok {
		return code
	}
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fail(stderr, "commands", err)
	}
	r, err := propose.Propose(propose.Options{Dir: dir, Input: in, Write: *write, Timeout: *timeout, Progress: stderr})
	if err != nil {
		return fail(stderr, "commands", err)
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fail(stderr, "commands", err)
	}
	fmt.Fprintf(stdout, "%s\n", b)
	if !r.OK {
		return exitFail
	}
	return exitOK
}
