package main

import (
	"slices"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/provider"
)

func TestDetectAgent(t *testing.T) {
	t.Parallel()
	ps := []*provider.Provider{{AgentEnv: []string{"CLAUDECODE"}}}
	tests := []struct {
		name  string
		env   map[string]string
		above bool
		want  bool
	}{
		{"REEVE_AGENT=1", map[string]string{"REEVE_AGENT": "1"}, false, true},
		{"REEVE_AGENT other than 1", map[string]string{"REEVE_AGENT": "yes"}, false, false},
		{"a provider's agent_env", map[string]string{"CLAUDECODE": "1"}, false, true},
		{"an agent's process above", nil, true, true},
		{"none of them", nil, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			getenv := func(k string) string { return tt.env[k] }
			if got := detectAgent(getenv, ps, func() bool { return tt.above }); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAgentTools(t *testing.T) {
	t.Parallel()
	ps := []*provider.Provider{{ID: "a", AgentEnv: []string{"A1", "A2"}}, {ID: "b", AgentEnv: []string{"B"}}}
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"none set", nil, nil},
		{"one tool's variable", map[string]string{"B": "1"}, []string{"b"}},
		{"both of a tool's variables: listed once", map[string]string{"A1": "1", "A2": "1"}, []string{"a"}},
		{"REEVE_AGENT names no tool", map[string]string{"REEVE_AGENT": "1"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := agentTools(func(k string) string { return tt.env[k] }, ps); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Listing the processes is slow, so the environment decides first.
func TestDetectAgentListsProcessesOnlyWhenNeeded(t *testing.T) {
	t.Parallel()
	above := func() bool { t.Fatal("listed the processes"); return false }
	detectAgent(func(string) string { return "1" }, nil, above)
}

func TestRunsAny(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		cmdlines []string
		want     bool
	}{
		{"by path with a space", []string{"/bin/zsh", "/Applications/My Tools/claude --resume"}, true},
		{"by name", []string{"claude"}, true},
		{"a longer name", []string{"claude-helper"}, false},
		{"no processes", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := runsAny(tt.cmdlines, []string{"claude"}); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
