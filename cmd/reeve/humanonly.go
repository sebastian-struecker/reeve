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

// inSession: reeve approve --in-session, which an agent may run.
func inSession(args []string) bool {
	return len(args) > 0 && args[0] == "approve" && slices.Contains(textx.FlagNames(args[1:]), "in-session")
}
