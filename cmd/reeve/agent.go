package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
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
	if code, ok := parseNone(fs, args, "usage: reeve rules [--provider <id>]", stdout, stderr); !ok {
		return code
	}
	var p *provider.Provider
	if *id != "" {
		var ok bool
		if p, ok = provider.Get(*id); !ok {
			return usageErr(stderr, "rules", fmt.Sprintf("provider %q is not one of %s", *id, strings.Join(provider.IDs(), ", ")))
		}
	}
	var decisions []string
	if l, err := config.Load(dir); err == nil { // outside a repo, the rules alone
		decisions = l.Decisions
	}
	fmt.Fprint(stdout, hook.Rules(p, decisions))
	return exitOK
}
