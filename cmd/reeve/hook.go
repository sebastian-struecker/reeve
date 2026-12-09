package main

import (
	"io"
	"os"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/hook"
	"github.com/sebastian-struecker/reeve/internal/provider"
)

func init() {
	commands["hook"] = command{"internal: called by a provider's plugin (reeve hook [--provider <id>] <event>)", runHook}
}

// runHook always returns 0: a tool may read exit 2 as "block", and a reeve
// failure must never block.
func runHook(h host, dir string, args []string, stdout, stderr io.Writer) (code int) {
	p, ok := provider.Bare()
	if len(args) == 3 && args[0] == "--provider" {
		p, ok = provider.Get(args[1])
		args = args[2:]
	} else if len(args) == 2 && strings.HasPrefix(args[0], "--provider=") {
		p, ok = provider.Get(strings.TrimPrefix(args[0], "--provider="))
		args = args[1:]
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "-") || !ok {
		// Exit 1, not the usual 2, for the same reason.
		usageErr(stderr, "hook", "usage: reeve hook [--provider "+strings.Join(provider.IDs(), "|")+"] <event> (reads the hook payload on stdin)")
		return exitFail
	}
	defer func() {
		if recover() != nil {
			code = 0
		}
	}()
	name := args[0]
	o := hook.Options{Dir: dir, Reviewer: os.Getenv("REEVE_REVIEWER") == "1", Now: h.now}
	res := hook.Run(name, o, func() (*event.Call, error) {
		data, err := io.ReadAll(io.LimitReader(os.Stdin, hook.MaxInput))
		if err != nil {
			return nil, err
		}
		c, err := p.Driver.Decode(data)
		if c != nil {
			c.Provider = p.ID
		}
		return c, err
	})
	if res != nil {
		if b, err := p.Driver.Encode(name, res); err == nil {
			stdout.Write(b)
		}
	}
	return 0
}
