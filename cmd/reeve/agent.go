package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/hook"
	"github.com/sebastian-struecker/reeve/internal/provider"
)

// reeve rules prints what a provider's SessionStart hook injects, for an
// agent whose tool has no reeve plugin.
func init() {
	commands["rules"] = command{"print the rules an agent follows (--provider <id>: in that tool's words)", runRules}
}

func runRules(_ host, dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("rules", stderr)
	id := fs.String("provider", "", "word the rules for this provider's tool ("+strings.Join(provider.IDs(), ", ")+")")
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 0 {
		return usageErr(stderr, "rules", "usage: reeve rules [--provider <id>]")
	}
	var p *provider.Provider
	if *id != "" {
		var ok bool
		if p, ok = provider.Get(*id); !ok {
			return usageErr(stderr, "rules", fmt.Sprintf("provider %q is not one of %s", *id, strings.Join(provider.IDs(), ", ")))
		}
	}
	fmt.Fprint(stdout, hook.Rules(p))
	return exitOK
}
