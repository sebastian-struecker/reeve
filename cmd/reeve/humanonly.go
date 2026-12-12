package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// humanOnly returns why reeve refuses args when an agent runs them, or "". It
// backs the hook for tools without a reeve plugin or whose hook can't block.
// The guards come from the defaults: a repo can't change them.
func humanOnly(agent bool, args []string) string {
	if !agent {
		return ""
	}
	d, err := config.Defaults()
	if err != nil {
		return ""
	}
	g := d.Guards.HumanOnly
	for _, hc := range g.Commands {
		w := strings.Fields(hc)
		if hc == "reeve approve" && inSession(args) {
			continue // it approves only with the ticket of a prompt the human answered
		}
		if len(w) > 1 && w[0] == "reeve" && len(args) >= len(w)-1 && strings.Join(args[:len(w)-1], " ") == strings.Join(w[1:], " ") {
			return fmt.Sprintf("`%s` is human-only, and an agent ran this reeve. Ask the human to run it in their own terminal.", hc)
		}
	}
	for _, name := range textx.FlagNames(args[1:]) {
		for _, f := range g.Flags {
			if name == strings.TrimLeft(f, "-") {
				return fmt.Sprintf("`%s` is a human-only flag, and an agent ran this reeve: only the human may skip a step, from their own terminal. Run the command without it.", f)
			}
		}
	}
	return ""
}

// inSession: reeve approve --in-session, which an agent may run. Only the
// bare flag counts: --in-session=false is plain reeve approve, and after
// "--" it is no flag.
func inSession(args []string) bool {
	if len(args) == 0 || args[0] != "approve" {
		return false
	}
	flags := args[1:]
	if i := slices.Index(flags, "--"); i >= 0 {
		flags = flags[:i]
	}
	return slices.Contains(flags, "--in-session") || slices.Contains(flags, "-in-session")
}
