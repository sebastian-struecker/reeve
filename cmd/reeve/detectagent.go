package main

import (
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/runx"
)

// detectAgent: REEVE_AGENT=1, any provider's agent_env (Claude Code sets
// CLAUDECODE=1 for the commands its agent runs) or, since an agent can unset
// those, above. Above runs last: it lists the processes.
func detectAgent(getenv func(string) string, ps []*provider.Provider, above func() bool) bool {
	if getenv("REEVE_AGENT") == "1" {
		return true
	}
	for _, p := range ps {
		for _, v := range p.AgentEnv {
			if getenv(v) != "" {
				return true
			}
		}
	}
	return above()
}

// agentTools are the providers whose agent_env is set: the tool running reeve,
// when its environment says so.
func agentTools(getenv func(string) string, ps []*provider.Provider) []string {
	var ids []string
	for _, p := range ps {
		for _, v := range p.AgentEnv {
			if getenv(v) != "" {
				ids = append(ids, p.ID)
				break
			}
		}
	}
	return ids
}

// agentAbove: a provider's agent_process is among reeve's parent processes.
func agentAbove(ps []*provider.Provider) bool {
	var names []string
	for _, p := range ps {
		names = append(names, p.AgentProcess...)
	}
	if len(names) == 0 {
		return false
	}
	return runsAny(runx.Ancestors(), names)
}

func runsAny(cmdlines, programs []string) bool {
	for _, args := range cmdlines {
		for _, n := range programs {
			if runx.Runs(args, n) {
				return true
			}
		}
	}
	return false
}
